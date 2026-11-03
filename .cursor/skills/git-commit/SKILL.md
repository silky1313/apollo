---
name: git-commit
description: 按约定式提交信息创建 git commit。用户要求提交代码、commit、git commit 时使用。格式为 type(scope): 中文摘要。scope 只允许 agent-server、video-server、web、infra、test、skill。
---

# Git 提交

用户明确要求提交时才创建 commit。提交步骤沿用已有 git 协议（并行 status / diff / log、HEREDOC、提交后 status）。本 skill 只规定信息格式。

信息只用一行，不加正文。

## 格式

```
feat(agent-server): xxx
feat(video-server): xxx
feat(web): xxx
```

`<type>(<scope>): <摘要>`

- 摘要用中文，说明这次改动，不加句号
- 一次提交只含一个 scope

## type

| 改动 | type |
|------|------|
| 新功能 | feat |
| 修复 | fix |
| 行为不变的结构调整 | refactor |
| 只改测试 | test |
| 只改文档 | docs |
| 构建、依赖、配置杂项 | chore |

## scope

只允许这 6 个，不新增其他 scope：

`agent-server`、`video-server`、`web`、`infra`、`test`、`skill`

`.cursor/skills/` 用 `skill`。`plan/` 是附属改动，并入相关 scope 的同一次提交。其余根目录文件同样并入相关 scope。

改动跨多个 scope 时，按 scope 拆成多次提交。同一逻辑必须一起入库时，scope 用主要目录。

## 示例

```
feat(agent-server): src按照职责拆分为两个文件夹
feat(video-server): 增加agent调用接口
fix(web): 修正播放器进度不同步
refactor(agent-server): config从平铺改为嵌套
chore(skill): 增加 git commit skill
```
