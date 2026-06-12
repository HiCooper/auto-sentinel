package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/hydra/sentinel-service/internal/config"
	"github.com/hydra/sentinel-service/internal/deepdiagnose"
	"github.com/hydra/sentinel-service/internal/model"
	"github.com/hydra/sentinel-service/internal/notify"
	"github.com/hydra/sentinel-service/pkg/errors"
	"github.com/hydra/sentinel-service/pkg/response"
)

// GitHubWebhookHandler handles incoming GitHub webhook events for issue tracking.
type GitHubWebhookHandler struct {
	db            *gorm.DB
	secret        string
	token         string
	labelSeverity map[string]string
}

// NewGitHubWebhookHandler creates a new GitHub webhook handler.
func NewGitHubWebhookHandler(db *gorm.DB, cfg config.GitHubConfig) *GitHubWebhookHandler {
	labelMap := make(map[string]string)
	if cfg.LabelSeverityMap != "" {
		_ = json.Unmarshal([]byte(cfg.LabelSeverityMap), &labelMap)
	}
	return &GitHubWebhookHandler{
		db:            db,
		secret:        cfg.WebhookSecret,
		token:         cfg.Token,
		labelSeverity: labelMap,
	}
}

// --- GitHub webhook payload types ---

type githubWebhookPayload struct {
	Action     string         `json:"action"`
	Issue      githubIssueObj `json:"issue"`
	Repository githubRepoObj  `json:"repository"`
}

type githubIssueObj struct {
	ID      int              `json:"id"`
	NodeID  string           `json:"node_id"`
	Number  int              `json:"number"`
	Title   string           `json:"title"`
	Body    string           `json:"body"`
	State   string           `json:"state"`
	HTMLURL string           `json:"html_url"`
	Labels  []githubLabelObj `json:"labels"`
	User    githubUserObj    `json:"user"`
}

type githubLabelObj struct {
	Name string `json:"name"`
}

type githubUserObj struct {
	Login string `json:"login"`
}

type githubRepoObj struct {
	FullName string `json:"full_name"`
}

// --- Webhook handler ---

// HandleGitHubWebhook is the main endpoint for receiving GitHub issue events.
func (h *GitHubWebhookHandler) HandleGitHubWebhook(c *gin.Context) {
	// 1. Verify HMAC-SHA256 signature
	body, err := h.verifySignature(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, errors.Unauthorized, "Invalid signature: "+err.Error())
		return
	}

	// 2. Parse payload
	var payload githubWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ValidationError, "Invalid JSON: "+err.Error())
		return
	}

	// 3. Only process "opened" action
	if payload.Action != "opened" {
		c.JSON(http.StatusOK, gin.H{"status": "ignored", "action": payload.Action})
		return
	}

	// 4. Match repository.full_name to a Service
	svc, found := h.matchService(payload.Repository.FullName)
	if !found {
		log.Printf("[sentinel] no service found for GitHub repo %s", payload.Repository.FullName)
		c.JSON(http.StatusOK, gin.H{"status": "no_service_match", "repo": payload.Repository.FullName})
		return
	}

	// 5. Check for duplicate by external_id (node_id)
	var existing model.Issue
	if h.db.Where("external_id = ?", payload.Issue.NodeID).First(&existing).Error == nil {
		c.JSON(http.StatusOK, gin.H{"status": "duplicate", "issue_id": existing.ID})
		return
	}

	// 6. Map labels to severity
	severity := h.mapLabelsToSeverity(payload.Issue.Labels)

	// 7. Build source metadata
	sourceMeta, _ := json.Marshal(map[string]interface{}{
		"repo_full_name":  payload.Repository.FullName,
		"issue_number":    payload.Issue.Number,
		"github_user":     payload.Issue.User.Login,
		"labels":          labelNames(payload.Issue.Labels),
		"github_issue_id": payload.Issue.ID,
	})

	// 8. Create Issue directly (NO threshold, NO dedup signature, NO DeepSeek triage)
	now := time.Now()
	issue := model.Issue{
		ServiceName: svc.Name,
		Title:       fmt.Sprintf("[GitHub] %s", payload.Issue.Title),
		Description: payload.Issue.Body,
		Category:    severityToCategory(severity),
		Severity:    severity,
		Status:      "open",
		Source:      "github_issue",
		ExternalID:  payload.Issue.NodeID,
		ExternalURL: payload.Issue.HTMLURL,
		SourceMeta:  datatypes.JSON(sourceMeta),
		FirstSeenAt: now,
		LastSeenAt:  now,
	}
	if err := h.db.Create(&issue).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, errors.InternalError, "Failed to create issue: "+err.Error())
		return
	}

	// 9. Timeline event
	h.db.Create(&model.IssueTimeline{
		IssueID:     issue.ID,
		EventType:   "github_issue_created",
		Description: fmt.Sprintf("Imported from GitHub issue #%d by @%s", payload.Issue.Number, payload.Issue.User.Login),
		CreatedAt:   now,
	})

	// 10. Notify (async)
	go func() {
		url := getSetting(h.db, "notify_dingtalk_url")
		notify.IssueCreated(url, issue.ID.String(), svc.Name, issue.Title, issue.Severity, issue.Category, issue.Severity)
	}()

	// 11. Trigger deep diagnosis asynchronously for high/critical (SKIP DeepSeek triage)
	if severity == "high" || severity == "critical" {
		go h.runDeepDiagnosis(issue, svc, payload.Issue.Body, payload.Issue.Title)
	}

	response.Success(c, gin.H{"status": "created", "issue_id": issue.ID})
}

// --- Signature verification ---

func (h *GitHubWebhookHandler) verifySignature(c *gin.Context) ([]byte, error) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return nil, err
	}
	// Restore body for later JSON binding
	c.Request.Body = io.NopCloser(bytes.NewBuffer(body))

	// If no secret configured, skip verification (accept unsigned webhooks)
	if h.secret == "" {
		return body, nil
	}

	sig := c.GetHeader("X-Hub-Signature-256")
	if sig == "" {
		return nil, fmt.Errorf("missing X-Hub-Signature-256 header")
	}

	mac := hmac.New(sha256.New, []byte(h.secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return nil, fmt.Errorf("signature mismatch")
	}
	return body, nil
}

// --- Service matching ---

func (h *GitHubWebhookHandler) matchService(fullName string) (model.Service, bool) {
	// Primary: match by Service.GitHubRepo
	var svc model.Service
	if h.db.Where("github_repo = ?", fullName).First(&svc).Error == nil {
		return svc, true
	}
	// Fallback: parse RepoURL
	return h.matchByRepoURL(fullName)
}

func (h *GitHubWebhookHandler) matchByRepoURL(fullName string) (model.Service, bool) {
	var services []model.Service
	h.db.Where("repo_url != ''").Find(&services)

	for _, svc := range services {
		if extractRepoFromURL(svc.RepoURL) == fullName {
			log.Printf("[sentinel] matched repo %s to service %s via RepoURL fallback", fullName, svc.Name)
			return svc, true
		}
	}
	return model.Service{}, false
}

func extractRepoFromURL(urlStr string) string {
	urlStr = strings.TrimSuffix(urlStr, ".git")
	re := regexp.MustCompile(`github\.com[/:]([^/]+/[^/]+)$`)
	matches := re.FindStringSubmatch(urlStr)
	if len(matches) == 2 {
		return matches[1]
	}
	return ""
}

// --- Label to severity mapping ---

func (h *GitHubWebhookHandler) mapLabelsToSeverity(labels []githubLabelObj) string {
	for _, label := range labels {
		if sev, ok := h.labelSeverity[strings.ToLower(label.Name)]; ok {
			return sev
		}
	}
	return "medium"
}

func labelNames(labels []githubLabelObj) []string {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = l.Name
	}
	return names
}

func severityToCategory(severity string) string {
	switch severity {
	case "critical":
		return "bug"
	case "high":
		return "bug"
	case "low":
		return "enhancement"
	default:
		return "unknown"
	}
}

// --- Deep diagnosis for GitHub issues ---

func (h *GitHubWebhookHandler) runDeepDiagnosis(issue model.Issue, svc model.Service, body, title string) {
	diagnoseInput := deepdiagnose.DiagnoseInput{
		ServiceName: svc.Name,
		Description: fmt.Sprintf("标题: %s\n\n描述:\n%s", title, body),
		RepoPath:    svc.RepoLocalPath,
		DocsPath:    svc.DocsPath,
	}

	deepResult, err := deepdiagnose.Diagnose(diagnoseInput)
	if err != nil {
		log.Printf("[sentinel] deep diagnosis failed for GitHub issue %s: %v", issue.ID, err)
		return
	}

	deepJSON, _ := json.Marshal(deepResult)
	h.db.Model(&issue).Update("deep_diagnosis", datatypes.JSON(deepJSON))

	h.db.Create(&model.IssueTimeline{
		IssueID:     issue.ID,
		EventType:   "deep_diagnosed",
		Description: fmt.Sprintf("Claude Code 精诊完成 (GitHub issue, conf: %d%%)", deepResult.Confidence),
	})
}

// --- Two-way sync: comment back to GitHub issue ---

// PostFixComment posts a comment on the original GitHub issue when the autofix PR is ready.
// It is called via the Pipeline's OnFixComplete callback after a successful fix.
func (h *GitHubWebhookHandler) PostFixComment(issue model.Issue) error {
	if issue.Source != "github_issue" || issue.ExternalURL == "" {
		return nil
	}
	if h.token == "" {
		log.Printf("[sentinel] GITHUB_TOKEN not set, cannot post comment")
		return fmt.Errorf("GITHUB_TOKEN not set")
	}

	owner, repo, issueNum, err := parseIssueURL(issue.ExternalURL)
	if err != nil {
		log.Printf("[sentinel] cannot parse issue URL %s: %v", issue.ExternalURL, err)
		return err
	}

	commentBody := fmt.Sprintf(
		"## 🤖 Sentinel Auto-Fix\n\n"+
			"A fix for this issue has been proposed:\n\n"+
			"- **PR**: %s\n"+
			"- **Branch**: `%s`\n"+
			"- **Sentinel Issue**: http://localhost:3000/issues/%s\n",
		issue.FixPRURL, issue.FixBranch, issue.ID,
	)

	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues/%d/comments", owner, repo, issueNum)
	reqBody, _ := json.Marshal(map[string]string{"body": commentBody})

	req, _ := http.NewRequest("POST", apiURL, bytes.NewReader(reqBody))
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[sentinel] failed to post comment to GitHub: %v", err)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		log.Printf("[sentinel] GitHub comment API returned %d: %s", resp.StatusCode, string(respBody))
		return fmt.Errorf("comment API returned %d", resp.StatusCode)
	}
	log.Printf("[sentinel] posted fix comment to %s/%s#%d", owner, repo, issueNum)
	return nil
}

func parseIssueURL(htmlURL string) (owner, repo string, issueNum int, err error) {
	re := regexp.MustCompile(`github\.com/([^/]+)/([^/]+)/issues/(\d+)`)
	matches := re.FindStringSubmatch(htmlURL)
	if len(matches) != 4 {
		return "", "", 0, fmt.Errorf("cannot parse GitHub issue URL: %s", htmlURL)
	}
	owner = matches[1]
	repo = matches[2]
	fmt.Sscanf(matches[3], "%d", &issueNum)
	return
}
