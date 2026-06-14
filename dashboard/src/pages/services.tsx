import { useEffect, useState } from 'react';
import Layout from '../components/Layout';
import { Service, fetchServices } from '../lib/api';

const BASE_URL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:9082';

export default function ServicesPage() {
  const [services, setServices] = useState<Service[]>([]);
  const [editing, setEditing] = useState<Service | null>(null);
  const [editDisplayName, setEditDisplayName] = useState('');
  const [editRepoURL, setEditRepoURL] = useState('');
  const [editGitHubRepo, setEditGitHubRepo] = useState('');
  const [editRepoBranch, setEditRepoBranch] = useState('');
  const [editOwnerTeam, setEditOwnerTeam] = useState('');
  const [repoPath, setRepoPath] = useState('');
  const [docsPath, setDocsPath] = useState('');
  const [showAdd, setShowAdd] = useState(false);
  const [newName, setNewName] = useState('');
  const [newDisplay, setNewDisplay] = useState('');
  const [newRepo, setNewRepo] = useState('');
  const [newTeam, setNewTeam] = useState('');
  // 日志采集
  const [logEnabled, setLogEnabled] = useState(false);
  const [logFiles, setLogFiles] = useState('');

  useEffect(() => { fetchServices().then(setServices); }, []);

  const openEdit = (svc: Service) => {
    setEditing(svc);
    setEditDisplayName(svc.display_name || '');
    setEditRepoURL(svc.repo_url || '');
    setEditGitHubRepo(svc.github_repo || '');
    setEditRepoBranch(svc.repo_branch || '');
    setEditOwnerTeam(svc.owner_team || '');
    setRepoPath(svc.repo_local_path || '');
    setDocsPath(svc.docs_path || '');
    // 从 config_json 解析日志采集配置
    const cfg = (svc as any).config_json;
    setLogEnabled(cfg?.enabled ?? false);
    setLogFiles(cfg?.log_files?.join('\n') ?? '');
  };

  const saveConfig = async () => {
    if (!editing) return;
    const logFileList = logFiles
      .split('\n')
      .map(s => s.trim())
      .filter(s => s !== '');
    await fetch(`${BASE_URL}/api/v1/services/${editing.name}/config`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        display_name: editDisplayName,
        repo_url: editRepoURL,
        github_repo: editGitHubRepo,
        repo_branch: editRepoBranch,
        owner_team: editOwnerTeam,
        repo_local_path: repoPath,
        docs_path: docsPath,
        config_json: {
          enabled: logEnabled,
          log_files: logFileList,
        },
      }),
    });
    setEditing(null);
    fetchServices().then(setServices);
  };

  const addService = async () => {
    if (!newName) return;
    await fetch(`${BASE_URL}/api/v1/services`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: newName, display_name: newDisplay, repo_url: newRepo, owner_team: newTeam }),
    });
    setShowAdd(false);
    fetchServices().then(setServices);
  };

  const inputStyle: React.CSSProperties = {
    width: '100%', padding: '8px 12px', background: 'var(--bg-card)',
    border: '1px solid var(--border)', borderRadius: 6,
    color: 'var(--text-primary)', fontSize: 13, fontFamily: 'var(--font-mono)', outline: 'none',
  };

  return (
    <Layout>
      <div style={{ padding: '24px 28px' }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 20 }}>
          <h2 style={{ fontSize: 18, fontWeight: 700, color: 'var(--text-primary)', fontFamily: 'var(--font-mono)' }}>服务配置</h2>
          <button onClick={() => setShowAdd(!showAdd)} style={{
            padding: '6px 16px', background: 'var(--accent)', color: '#000',
            border: 'none', borderRadius: 'var(--radius)', cursor: 'pointer',
            fontSize: 12, fontWeight: 500, fontFamily: 'var(--font-sans)',
          }}>+ 添加服务</button>
        </div>

        <div style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 20 }}>
          为每个服务配置代码仓库路径和文档路径，Claude Code 精诊阶段会读取这些信息进行深度分析。
        </div>

        {showAdd && (
          <div style={{ background: 'var(--bg-card)', border: '1px solid var(--accent)', borderRadius: 'var(--radius)', padding: 20, marginBottom: 20 }}>
            <div style={{ fontSize: 14, fontWeight: 600, color: 'var(--accent)', marginBottom: 16 }}>注册新服务</div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
              <div>
                <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>服务名称 *</label>
                <input value={newName} onChange={e => setNewName(e.target.value)} placeholder="hydra-wall" style={inputStyle} />
              </div>
              <div>
                <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>显示名称</label>
                <input value={newDisplay} onChange={e => setNewDisplay(e.target.value)} placeholder="Hydra 付费墙" style={inputStyle} />
              </div>
              <div>
                <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>Git 仓库</label>
                <input value={newRepo} onChange={e => setNewRepo(e.target.value)} placeholder="https://github.com/xxx" style={inputStyle} />
              </div>
              <div>
              </div>
            </div>
            <div style={{ display: 'flex', gap: 8, marginTop: 16 }}>
              <button onClick={addService} style={{ padding: '6px 20px', background: 'var(--accent)', color: '#000', border: 'none', borderRadius: 'var(--radius)', cursor: 'pointer', fontSize: 13, fontWeight: 500, fontFamily: 'var(--font-sans)' }}>创建</button>
              <button onClick={() => setShowAdd(false)} style={{ padding: '6px 20px', background: 'transparent', color: 'var(--text-muted)', border: '1px solid var(--border)', borderRadius: 'var(--radius)', cursor: 'pointer', fontSize: 13, fontFamily: 'var(--font-sans)' }}>取消</button>
            </div>
          </div>
        )}

        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          {services.map(svc => (
            <div key={svc.id} style={{ background: 'var(--bg-card)', border: editing?.id === svc.id ? '1px solid var(--accent)' : '1px solid var(--border)', borderRadius: 'var(--radius)', padding: '18px 20px', transition: 'var(--transition)' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 8 }}>
                <div>
                  <span style={{ fontFamily: 'var(--font-mono)', fontSize: 15, fontWeight: 600, color: 'var(--text-primary)' }}>{svc.display_name || svc.name}</span>
                  <span style={{ marginLeft: 8, fontSize: 12, color: 'var(--text-muted)', fontFamily: 'var(--font-mono)' }}>{svc.name}</span>
                </div>
                <button onClick={() => openEdit(svc)} style={{ padding: '5px 14px', background: editing?.id === svc.id ? 'var(--accent)' : 'var(--bg-hover)', color: editing?.id === svc.id ? '#000' : 'var(--text-primary)', border: '1px solid var(--border)', borderRadius: 'var(--radius)', cursor: 'pointer', fontSize: 12, fontFamily: 'var(--font-sans)', transition: 'var(--transition)' }}>配置</button>
              </div>
              <div style={{ display: 'flex', gap: 24, fontSize: 12, color: 'var(--text-muted)', flexWrap: 'wrap' }}>
                <span>Repo: {svc.repo_url || '-'}</span>
                <span>GitHub: {svc.github_repo || '-'}</span>
                <span>Branch: {svc.repo_branch || 'main'}</span>
                <span style={{ color: svc.repo_local_path ? 'var(--accent)' : 'var(--text-muted)' }}>本地路径: {svc.repo_local_path || '未配置'}</span>
                <span style={{ color: svc.docs_path ? 'var(--accent)' : 'var(--text-muted)' }}>文档: {svc.docs_path || '未配置'}</span>
              </div>
              {editing?.id === svc.id && (
                <div style={{ marginTop: 16, padding: '16px', background: 'var(--bg-primary)', borderRadius: 'var(--radius)', display: 'flex', flexDirection: 'column', gap: 12 }}>
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
                    <div>
                      <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>显示名称</label>
                      <input value={editDisplayName} onChange={e => setEditDisplayName(e.target.value)} placeholder="显示名称" style={inputStyle} />
                    </div>
                    <div>
                      <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>团队</label>
                      <input value={editOwnerTeam} onChange={e => setEditOwnerTeam(e.target.value)} placeholder="负责团队" style={inputStyle} />
                    </div>
                    <div>
                      <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>Git 仓库 URL</label>
                      <input value={editRepoURL} onChange={e => setEditRepoURL(e.target.value)} placeholder="https://github.com/owner/repo" style={inputStyle} />
                    </div>
                    <div>
                      <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>GitHub Repo (owner/repo)</label>
                      <input value={editGitHubRepo} onChange={e => setEditGitHubRepo(e.target.value)} placeholder="owner/repo" style={inputStyle} />
                    </div>
                    <div>
                      <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>默认分支</label>
                      <input value={editRepoBranch} onChange={e => setEditRepoBranch(e.target.value)} placeholder="main" style={inputStyle} />
                    </div>
                  </div>
                  <div style={{ borderTop: '1px solid var(--border)', marginTop: 4, paddingTop: 12 }}>
                    <div style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 8 }}>Claude Code 路径配置</div>
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
                      <div>
                        <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>本地仓库路径</label>
                        <input value={repoPath} onChange={e => setRepoPath(e.target.value)} placeholder="/path/to/repo" style={inputStyle} />
                      </div>
                      <div>
                        <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>文档路径</label>
                        <input value={docsPath} onChange={e => setDocsPath(e.target.value)} placeholder="docs-site/dev/wall/" style={inputStyle} />
                      </div>
                    </div>
                  </div>
                  <div style={{ borderTop: '1px solid var(--accent)', marginTop: 4, paddingTop: 12 }}>
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 10 }}>
                      <div>
                        <span style={{ fontSize: 12, color: '#f59e0b', fontWeight: 600 }}>⚡ 日志采集</span>
                        <span style={{ fontSize: 11, color: 'var(--text-muted)', marginLeft: 8 }}>Sentinel Plugin 拉取此配置</span>
                      </div>
                      <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer' }}>
                        <span style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{logEnabled ? '已启用' : '已禁用'}</span>
                        <input type="checkbox" checked={logEnabled} onChange={e => setLogEnabled(e.target.checked)}
                          style={{ width: 16, height: 16, cursor: 'pointer', accentColor: 'var(--accent)' }} />
                      </label>
                    </div>
                    {logEnabled && (
                      <div>
                        <label style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 4 }}>
                          日志文件路径（一行一个，相对路径基于 SENTINEL_LOG_BASE_PATH）
                        </label>
                        <textarea value={logFiles} onChange={e => setLogFiles(e.target.value)}
                          placeholder={"logs/common_error.log\nlogs/app.log"}
                          rows={3}
                          style={{ ...inputStyle, fontFamily: 'var(--font-mono)', resize: 'vertical' }} />
                      </div>
                    )}
                  </div>
                  <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                    <button onClick={saveConfig} style={{ padding: '6px 20px', background: 'var(--accent)', color: '#000', border: 'none', borderRadius: 'var(--radius)', cursor: 'pointer', fontSize: 13, fontWeight: 500, fontFamily: 'var(--font-sans)' }}>保存</button>
                    <button onClick={() => setEditing(null)} style={{ padding: '6px 20px', background: 'transparent', color: 'var(--text-muted)', border: '1px solid var(--border)', borderRadius: 'var(--radius)', cursor: 'pointer', fontSize: 13, fontFamily: 'var(--font-sans)' }}>取消</button>
                  </div>
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </Layout>
  );
}
