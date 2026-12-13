<p align="center">
  <img src="icon/slots/icon_256.png" width="96" alt="世界之声 fnradio" /><br/>
</p>

<h1 align="center">世界之声 · fnradio</h1>

<p align="center">
  飞牛 fnOS 原生在线电台应用 — 全球电台搜索 / 播放 / 收藏，打通飞牛音乐，Go 单二进制无 Docker
</p>

<p align="center">
  <img alt="FPK" src="https://img.shields.io/badge/FPK-0.0.65-2563eb?style=flat-square">
  <img alt="Go" src="https://img.shields.io/badge/Go-single_binary-00add8?style=flat-square&logo=go&logoColor=white">
  <img alt="Platform" src="https://img.shields.io/badge/fnOS-x86__64_%7C_arm64-7c3aed?style=flat-square">
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/License-MIT-111827?style=flat-square"></a>
</p>

<p align="center">
  <a href="https://github.com/Blue-Mink/fnradio/releases/latest">下载 FPK</a> ·
  <a href="icon/DESIGN.md">图标设计说明</a> ·
  <a href="https://github.com/Blue-Mink/fnradio/releases">更新日志</a> ·
  <a href="source/go-src/README.md">Go 源码说明</a> ·
  <a href="https://github.com/Blue-Mink/fnradio/issues">反馈问题</a>
</p>

## 安装

| # | 做什么 | 说明 |
| --- | --- | --- |
| 1 | [下载 FPK](https://github.com/Blue-Mink/fnradio/releases/latest) | 当前 `0.0.65` · x86-64 `0c2b98af…` / arm64 `fa094c86…`（校验值见 [fpk.sha256](fpk.sha256)） |
| 2 | 应用中心 → 手动安装 | 向导可改 Web 端口（默认 `32610`）；`--volume 1` |
| 3 | 桌面打开「世界之声」 | 统一网关入口 `/app/fnradio/`，继承面板登录 |
| 4 | （可选）自定义数据源 | 设置环境变量 `FNRADIO_CONFIG_URL` 指向裸文件根地址；不设则用内置清单（离线可用） |

运行要求：fnOS x86-64 / arm64。无 Docker、无 Python 依赖（Go 单二进制 + 前端内嵌，整包约 4.4 MB）。

> [!TIP]
> 卸载向导可选「保留数据 / 删除数据」。桌面图标 URL 带 `max-age=604800 immutable`，换图标后需 Ctrl+Shift+R 强刷。

## 能力一览

| 能力 | 说明 |
| --- | --- |
| 电台发现 | 搜索 / 流派 / 年代 / 国家地区 / 语言多分组，首页自定义排序与手动添加 |
| 连通状态 | 列表圆点四级——绿=可连通 / 橙=不稳定 / 黄=失败 / 灰=待检 |
| 播放与收藏 | 收藏 / 历史 / 主题切换 / 多语言界面；直播流代理回退 + 可开关科学加速 |
| 飞牛音乐打通 | 电台同步进「歌单」，与「飞牛音源扩展」socket 链式共存（配置互不删除） |
| 移动端适配 | 390px 无横向溢出，桌面/列表图标走飞牛两条独立通道（全高清 640 口径，见 [DESIGN.md](icon/DESIGN.md)） |

## 工作原理

```mermaid
flowchart LR
  A[飞牛桌面/网关<br/>/app/fnradio/] --> B[Go 单二进制<br/>web embed]
  B --> C{功能}
  C --> D[首页多分组<br/>radio-browser 多镜像]
  C --> E[直播流代理<br/>回退/科学加速]
  C --> F[飞牛音乐 socket<br/>链式接入]
  B --> G[设置页<br/>数据源/端口/关于]
```

## 开发

| 路径 | 用途 |
| --- | --- |
| `source/go-src/` | Go 单二进制源码（Go 1.27.4，模块 `github.com/Blue-Mink/fnradio`）；web 前端 `go:embed` 内嵌 |
| `source/` | FPK 打包树（manifest / cmd / config / wizard / app） |
| `icon/` | 图标母版与槽位，设计见 [DESIGN.md](icon/DESIGN.md) |
| `scripts/` | 脱敏审计与 CI 门禁脚本 |

Go 依赖 `github.com/Blue-Mink/gosvg`（自研 SVG 渲染器，独立公开仓库）已在 `go.mod` 中以 `require github.com/Blue-Mink/gosvg v0.5.0` 正规声明，公开 CI 可直接重建，无需本地 `replace`。更细的源码结构见 [Go 源码说明](source/go-src/README.md)。

### 构建 FPK

仓库自带 [build_gradio.py](build_gradio.py)：复制打包树、排除缓存与依赖、`fnpack build`，再按版本命名并生成 `.sha256`。只需给出 fnpack 1.3.4 的路径（默认签名打包）：

```bash
FNPACK_BIN=<fnpack 1.3.4 路径> python3 build_gradio.py
# 产物：dist/fnradio-<version>-fnos-amd64.fpk (+ .sha256)
```

arm64 发布包用同一棵打包树、逐架构替换 `app/bin/fnradio` 后打包（`manifest.platform` 相应改为 `arm`）；版本号取自 `source/manifest`，构建时经 `-ldflags -X …AppVersion` 注入，装机后由平台 `TRIM_APPVER` 覆盖为权威值。发布产物可用 [fn-fpk-builder-skill](https://github.com/Blue-Mink/fn-fpk-builder-skill) 的 `fpk.py inspect --target-arch amd64|arm64` 审计原生架构、`{0}` 图标槽位与 manifest.checksum。

> [!NOTE]
> `manifest.checksum` 由 fnpack 写入包内 manifest（= MD5(app.tgz)），随 gzip 时间戳变化，源码树 `source/manifest` 不含该字段。`icon/slots/` 是图标母版落点，`source/app/ui/images/` 才是 FPK 真正取用的槽位，两者 md5 必须一致。

### CI 门禁

```bash
python3 scripts/audit_repo.py --root .          # 脱敏 / 元信息 / 脚本语法 / 打包树
python3 scripts/ci_gate.py --root .             # 全门禁（gosvg 为公开 module，CI 正常重建 Go）
```

GitHub Actions 在 push / PR 时自动跑同一份 `ci_gate.py`（见 `.github/workflows/ci.yml`），本地与 CI 等价。

## 许可与致谢

本项目遵循 [MIT License](LICENSE)。电台数据来自 radio-browser 社区与公开合集；不含任何直播流内容，版权归各电台所有。图标基于用户提供的参考素材高清化，设计说明见 [icon/DESIGN.md](icon/DESIGN.md)。

---

<p align="center">如果觉得好用，顺手点个 ⭐ Star 支持一下！<br/>Made with ❤️ by <a href="https://github.com/Blue-Mink">Blue-Mink</a></p>

