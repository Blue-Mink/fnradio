<p align="center">
  <img src="icon/slots/icon_256.png" width="96" alt="世界之声 fnradio" /><br/>
</p>

<h1 align="center">世界之声 · fnradio</h1>

<p align="center">
  飞牛 fnOS 原生在线电台应用 — 全球电台搜索 / 播放 / 收藏，打通飞牛音乐，Go 单二进制无 Docker
</p>

<p align="center">
  <img alt="FPK" src="https://img.shields.io/badge/FPK-0.0.63-2563eb?style=flat-square">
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
| 1 | [下载 FPK](https://github.com/Blue-Mink/fnradio/releases/latest) | 当前 `0.0.63` · x86-64 `4edc830e…` / arm64 `b66fbf3e…`（校验值见 [fpk.sha256](fpk.sha256)） |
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
| 连通状态 | 列表圆点显示可连通 / 不稳定 / 失败 / 待检，绿=可连、橙=不稳、黄=失败、灰=待检 |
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

源码位于 `source/go-src/`（Go 1.27.4，模块 `github.com/Blue-Mink/fnradio`），前端 web 资源 `go:embed` 内嵌；`source/` 为打包树，`icon/` 为图标资产与 [设计说明](icon/DESIGN.md)。

### 构建与打包（fn-fpk-builder-skill 标准流程）

本项目使用 [fn-fpk-builder-skill](https://github.com/Blue-Mink/fn-fpk-builder-skill) 的 `fpk.py` 构建双架构 FPK——源树只读、staging 隔离、构建前后双审计：

```bash
SKILL=<fn-fpk-builder-skill 目录>
FNPACK=<技能缓存的 fnpack 1.2.3>

# 1) 公共项目树：manifest / cmd / config / wizard / ICON* / app/ui（不含架构二进制）
# 2) 二进制：Go 1.27.4 交叉编译，CGO_ENABLED=0
cd source/go-src
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath \
  -ldflags "-s -w -X github.com/Blue-Mink/fnradio/internal/relay.AppVersion=0.0.63" \
  -o <project>/app/bin/fnradio .
# arm64: GOARCH=arm64，输出到 <overlay-arm64>/app/bin/fnradio

# 3) 技能构建（overlay 只放对应架构二进制，manifest platform 自动改写）
python3 $SKILL/scripts/fpk.py build --fnpack $FNPACK \
  --project <project> --out dist \
  --arch both --overlay-amd64 <overlay-amd64> --overlay-arm64 <overlay-arm64> \
  --version 0.0.63

# 4) 双架构产物审计（native binaries 架构 / {0} 图标槽位 / manifest.checksum）
python3 $SKILL/scripts/fpk.py inspect dist/fnradio-0.0.63-fnos-amd64.fpk --target-arch amd64
python3 $SKILL/scripts/fpk.py inspect dist/fnradio-0.0.63-fnos-arm64.fpk --target-arch arm64
```

> [!NOTE]
> `manifest.checksum` 由 fnpack 写入包内 manifest（= MD5(app.tgz)），随 gzip 时间戳变化；源码树 `source/manifest` 不含该字段。`icon/slots/` 是图标母版落点，`source/app/ui/images/` 才是 FPK 真正取用的槽位，两者 md5 必须一致。

### CI 门禁

```bash
python3 scripts/audit_repo.py --root .          # 脱敏 / 元信息 / 脚本语法 / 打包树
python3 scripts/ci_gate.py --root . --skip-go   # 全门禁（--skip-go：gosvg 私有依赖不在公开 CI）
```

GitHub Actions 在 push / PR 时自动跑同一份 `ci_gate.py`（见 `.github/workflows/ci.yml`），本地与 CI 等价。

## 许可与致谢

本项目遵循 [MIT License](LICENSE)。电台数据来自 radio-browser 社区与公开合集；不含任何直播流内容，版权归各电台所有。图标基于用户提供的参考素材高清化，设计说明见 [icon/DESIGN.md](icon/DESIGN.md)。

---

<p align="center">如果觉得好用，顺手点个 ⭐ Star 支持一下！<br/>Made with ❤️ by <a href="https://github.com/Blue-Mink">Blue-Mink</a></p>

