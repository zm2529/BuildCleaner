# BuildCleaner

> 扫描本机代码仓库，找出常见构建产物、缓存目录和派生文件，并在确认后统一清理。

BuildCleaner 是一个用 Go 编写的命令行工具，适合在 macOS（也支持 Linux）上批量整理本地开发环境。它会先识别仓库，再根据技术栈生成清理计划；你可以先预览、再选择、最后执行删除，而不是盲目 `rm -rf`。

## 为什么要用它

如果你同时维护 iOS、Flutter、Android、Node.js、Python、Rust、Go 或 C/C++ 项目，本机会不断积累：

- `build` / `dist` / `target` / `.next` 等构建目录
- Flutter、Gradle、Pytest、SwiftPM 等工具缓存
- Xcode `DerivedData` 之类的派生目录

这些目录通常体积大、可再生成、手动清理又分散。BuildCleaner 的目标是：

- 自动发现仓库
- 根据技术栈推断可安全清理的目录
- 先展示计划，再执行删除
- 记录你的默认选择策略，减少重复操作

## 特性

- 自动扫描 Git / Mercurial 仓库
- 自动识别技术栈并生成清理计划
- 支持交互式 TUI 和普通终端模式
- 支持仅扫描不删除
- 支持默认清理 / 默认跳过两种选择策略
- 支持清理与仓库关联的 Xcode `DerivedData`
- 对外部目录和符号链接做额外保护，避免误删

## 安装

> 当前**不提供 Homebrew 发布**。请使用 npm、GitHub Releases，或从源码构建。

### 方式一：npm 全局安装

```bash
npm install -g buildcleaner
```

安装后可直接运行：

```bash
buildcleaner
```

npm 包会在安装时自动下载当前平台对应的预编译二进制。

### 方式二：下载预编译二进制

从 GitHub Releases 下载与你平台匹配的压缩包，例如：

- `buildcleaner_<version>_darwin_arm64.tar.gz`
- `buildcleaner_<version>_darwin_amd64.tar.gz`
- `buildcleaner_<version>_linux_arm64.tar.gz`
- `buildcleaner_<version>_linux_amd64.tar.gz`

解压后把 `buildcleaner` 放到你的 `PATH` 中即可。

### 方式三：从源码构建

要求：Go 1.26+

```bash
git clone <your-fork-or-repo-url>
cd CodeClean
go build -o buildcleaner ./cmd/buildcleaner
```

## 快速开始

### 先做一次只读扫描

```bash
buildcleaner scan ~/code
```

示例输出会包含：

- 检测到的仓库数量
- 每个仓库的路径、仓库类型、技术栈
- 每个仓库预计可回收空间
- 将被清理的候选目录

### 再执行交互式清理

```bash
buildcleaner ~/code
```

如果你不传路径，BuildCleaner 会默认从你的 **Home 目录** 开始扫描。

执行流程是：

1. 扫描仓库
2. 展示候选仓库和预计可回收空间
3. 让你选择要清理哪些仓库
4. 二次确认
5. 执行删除并输出结果

## 命令说明

### `buildcleaner scan [path...]`

只扫描，不删除任何文件。

适合用于：

- 先看哪些目录会被清理
- 评估可回收空间
- 在 CI 或脚本里做只读检查

```bash
buildcleaner scan ~/code ~/work
```

### `buildcleaner [path...]`

扫描并进入交互式选择流程。

```bash
buildcleaner ~/code
```

### `buildcleaner doctor`

输出当前环境和配置文件位置，用于排查问题。

```bash
buildcleaner doctor
```

### `buildcleaner config --mode <mode>`

设置默认选择策略。

```bash
buildcleaner config --mode default_clean
buildcleaner config --mode default_skip
```

支持的模式：

- `default_clean`：默认清理所有仓库，配置列表中的仓库默认跳过
- `default_skip`：默认跳过所有仓库，配置列表中的仓库默认选中

## 交互方式

### TUI 模式

在支持 TUI 的终端中，BuildCleaner 会进入交互界面。常用按键：

- `↑` / `↓` 或 `j` / `k`：移动光标
- `space`：切换当前仓库是否选中
- `a`：全选 / 全不选
- `m`：切换默认策略模式
- `s`：切换排序方式
- `o`：打开当前仓库目录
- `p`：预览当前仓库的清理目标
- `Enter` / `c`：进入确认页
- `y` / `yes`：确认执行
- `n` / `q`：取消

### 普通终端模式

如果当前环境不支持 TUI，会自动退化为行式交互，按提示输入数字或命令即可。

## 配置文件

默认配置文件位置：

```text
~/.buildcleaner/config.json
```

BuildCleaner 会自动保存：

- 当前模式（`default_clean` / `default_skip`）
- 你的仓库选择策略列表
- 扫描配置（最大深度、是否跟随软链接、忽略目录名等）

典型结构如下：

```json
{
  "version": 1,
  "mode": "default_clean",
  "list": [],
  "scan": {
    "max_depth": 8,
    "follow_symlinks": false,
    "ignore_dir_names": [".git", "node_modules", ".cache"]
  }
}
```

## 当前支持的技术栈

BuildCleaner 会根据仓库内容自动识别技术栈，并按规则生成候选清理目录。目前覆盖：

- Apple / Xcode / SwiftPM
- Flutter
- Android / Gradle
- Node.js
- Python
- Rust
- Go
- C / C++
- Dart

一些典型清理目标包括：

- Apple: `build`、`.build`、`DerivedSources`、关联 `DerivedData`
- Flutter: `.dart_tool`、`build`、`ios/Flutter/ephemeral`、`android/.gradle`
- Android: `.gradle`、模块级 `build`、`out`
- Node.js: `dist`、`build`、`.next`、`.nuxt`、`.turbo`、`coverage`
- Python: `dist`、`.pytest_cache`、`__pycache__`、`.tox`、`.nox`
- Rust: `target`
- Go: `bin`、`dist`
- C/C++: `build`、`CMakeFiles`、`compile_commands.json`、`meson-out`

## 安全策略

BuildCleaner 不是“看见就删”，它内置了几层保护：

- 只对识别出的仓库生成清理计划
- 默认先展示计划，再等待确认
- 外部目录（例如关联 `DerivedData`）会校验与仓库名的关联关系
- 符号链接不会被直接删除
- 不存在或无权限的路径会记入失败报告，而不是静默忽略

## npm 包的环境变量

如果你通过 npm 安装，可以用下面的环境变量覆盖二进制下载地址：

- `BUILDCLEANER_RELEASE_BASE_URL`：覆盖 release 下载基础地址
- `BUILDCLEANER_TARBALL_URL`：直接指定 tarball 下载地址

## 开发

运行测试：

```bash
go test ./...
pytest -q test/release
```

本仓库当前包含：

- `cmd/buildcleaner/`：CLI 入口
- `internal/discovery/`：仓库发现与技术栈识别
- `internal/cleaners/`：清理规则
- `internal/planner/`：清理计划生成与空间估算
- `internal/executor/`：执行删除与失败归类
- `internal/ui/`：TUI / 行式交互界面
- `internal/report/`：计划与结果输出格式化
- `packaging/npm/`：npm 包装层

## 发布说明

当前仓库以 **GitHub Releases + npm wrapper** 为主。

如果你维护发布流程：

- 生成平台二进制压缩包
- 上传到 GitHub Releases
- 更新 `packaging/npm/package.json` 版本
- 发布 npm 包

仓库中仍可能保留历史 Homebrew 相关文件，但它们不属于当前对外发布方式。
