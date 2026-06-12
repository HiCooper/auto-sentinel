---
layout: home

hero:
  name: "星河哨兵"
  text: "AI 驱动的错误观测与自愈平台"
  tagline: "从错误发生到 PR 闭环，全链路自动化"
  actions:
    - theme: brand
      text: 快速开始
      link: /guide/getting-started
    - theme: alt
      text: 技术架构
      link: /dev/

features:
  - icon: 🔍
    title: 智能采集与去重
    details: Sidecar 零侵入采集，Error Signature 算法归并同类错误，避免告警风暴

  - icon: 🧠
    title: AI 智能分诊
    details: LLM 自动分类、评估严重性、判断可修复性，持续学习优化

  - icon: 🔧
    title: 自动修复闭环
    details: 低风险 bug 自动生成修复代码、运行测试、提交 PR，全链路自动化

  - icon: 🛡️
    title: 6 层安全边界
    details: 全局黑名单 + 服务级黑名单 + AI 评估 + 严重性阈值 + 变更范围检查 + CI Gate

  - icon: ✅
    title: 审批工作流
    details: 高风险 issue 推送 Dashboard，人工 Approve/Reject/Assign，反馈优化模型

  - icon: 📊
    title: 可视化看板
    details: Issue 看板、审批队列、修复追踪、MTTR 统计，全方位掌握系统健康
