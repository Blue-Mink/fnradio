# fnradio Go 源码存档

本目录是「世界之声」应用 Go 单二进制版（0.0.1 起）的完整源码存档，与
`source/app/bin/fnradio` 编译产物同源，用于追溯与重建。

## 结构

- `main.go` — 入口（单进程集成 /rb、/imgproxy、电台中继、网关 sidecar）
- `internal/core` — 电台数据模型（track、metadata）
- `internal/cover` — 封面渲染（自研 gosvg SVG 渲染器 + 内嵌素材）
- `internal/relay` — 飞牛音乐 socket 中继（含 10s 自愈 watchdog）
- `internal/gwproxy` — 统一网关 sidecar
- `internal/server` — HTTP 服务 + 前端（go:embed 内嵌 web/）
- `internal/takeover` — 飞牛音乐 socket 接管/恢复（SO_PEERCRED 身份识别）
- `scripts/` — 封面素材提取等辅助脚本

## 依赖

- 模块 `github.com/Blue-Mink/fnradio`（Go 1.27.3）
- `github.com/Blue-Mink/gosvg`（自研纯 Go SVG 渲染器，独立仓库，见
  `bluemink/gosvg`；`go.mod` 中 `replace github.com/Blue-Mink/gosvg => ../gosvg`
  指向其本地克隆，构建时需先就位该依赖）
- `golang.org/x/image`、`golang.org/x/sys`、`golang.org/x/text`

## 重建二进制

```bash
cd go-src
go build -trimpath -ldflags "-s -w" -o fnradio .
```

产物替换 `source/app/bin/fnradio` 后走 `build_gradio.py` 重打包 FPK。

## 版本对应

| 版本 | 主要变更 |
|------|----------|
| 0.0.7 | relay socket 竞态修复（SetUnlinkOnClose + 停机判归属 + 10s 自愈 watchdog）|
| 0.0.6 | 网关封面图标 307 修复 + 列表连通状态圆点 |
| 0.0.1 | 架构重写为 Go 单二进制（去 Docker/Python）|
