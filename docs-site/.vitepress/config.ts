import { defineConfig } from 'vitepress'
import { withMermaid } from 'vitepress-plugin-mermaid'

export default withMermaid(defineConfig({
  vite: {},
  title: '星河哨兵',
  description: 'Sentinel — AI 驱动的错误观测与自愈平台',
  base: '/sentinel/',
  lang: 'zh-CN',

  head: [
    ['link', { rel: 'icon', href: '/logo.svg' }],
    ['meta', { name: 'theme-color', content: '#3b82f6' }],
  ],

  themeConfig: {
    logo: '/logo.svg',

    nav: [
      { text: '使用指南', link: '/guide/', activeMatch: '^/guide/' },
      { text: '技术文档', link: '/dev/', activeMatch: '^/dev/' },
    ],

    sidebar: {
      '/guide/': [
        {
          text: '使用指南',
          items: [
            { text: '产品概述', link: '/guide/' },
            { text: '服务接入指南', link: '/guide/getting-started' },
            { text: '日志采集插件部署', link: '/guide/plugin' },
          ],
        },
        {
          text: '安全配置',
          items: [
            { text: '安全规则', link: '/guide/safety-rules' },
          ],
        },
      ],
      '/dev/': [
        {
          text: '架构设计',
          items: [
            { text: '整体架构', link: '/dev/' },
            { text: '架构详解', link: '/dev/architecture' },
          ],
        },
        {
          text: '核心流程',
          items: [
            { text: '自动修复工作流', link: '/dev/auto-fix-workflow' },
            { text: 'sentinel.yaml 参考', link: '/dev/sentinel-yaml-reference' },
          ],
        },
      ],
    },

    socialLinks: [
      { icon: 'github', link: 'https://github.com/HiCooper/auto-sentinel' },
    ],

    search: {
      provider: 'local',
    },

    editLink: {
      pattern: 'https://github.com/HiCooper/auto-sentinel/edit/main/docs-site/:path',
      text: '在 GitHub 上编辑此页',
    },

    docFooter: {
      prev: '上一页',
      next: '下一页',
    },

    outline: {
      level: [2, 3],
      label: '页面导航',
    },

    returnToTopLabel: '回到顶部',
    sidebarMenuLabel: '菜单',
  },

  markdown: {
    lineNumbers: true,
  },

  mermaid: {
    theme: 'base',
  },

  ignoreDeadLinks: true,
}))
