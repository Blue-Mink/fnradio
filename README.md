# 世界之声 fnradio

<p align="center">
  <img src="icon/slots/icon_256.png" width="128" alt="世界之声"/>
</p>

**世界之声（fnradio）** 是一个飞牛 fnOS 原生在线电台应用：Go 单二进制、无 Docker、无 Python 依赖，前端内嵌，安装即用、启动秒级完成。

> 本项目是从「全球电台」（moli-xia/global-radio 1.5.x，Docker/Python 架构）拆分出的独立产品线：自研 Go 原生架构（0.0.x），appname `fnradio`、显示名「世界之声」，与上游产品互不影响。

## 功能

- 电台搜索 / 播放 / 收藏 / 历史 / 主题切换 / 多国语言界面
- 首页多分组：快速入口、流派（28+）、年代、国家/地区、语言、手动添加电台，组内长按拖动排序
- 电台数据源多镜像（radio-browser 社区源）+ 中国电台数据源（czyt / dazui / 央广 CNR 等社区接口，设置页只读列出真实接口地址），列表带连通状态圆点（绿=可联通 / 橙=不稳定 / 黄=失败 / 灰=待检测）
- 直播流代理回退 + 设置页「科学加速」代理（HTTP/HTTPS/SOCKS，可开关、失效自动回退直连）
- **打通飞牛音乐**：电台同步进飞牛音乐「歌单」（热门/流派/年代/国家分类歌单），登录飞牛即可在音乐里收听
  - 与「飞牛音源扩展」共存：通过 socket 接管工作，同时启用时自动**链式接入**（电台中继 → 音源扩展 → 官方），互不删除配置
- 移动端适配（安全区、贴底 Dock）；安装/卸载向导（端口、数据目录、保留或删除数据）
- 桌面入口走飞牛统一网关（`/app/fnradio/`），封面由自研纯 Go SVG 渲染器 gosvg 绘制（见 `source/go-src/go.mod` replace 指向）

## 安装

当前版本 **v0.0.39**。从 FnDepot 应用商店搜索「世界之声」，或手动安装 Release 里的 FPK：

```bash
appcenter-cli install-fpk fnradio-0.0.39-fnos-amd64.fpk --volume 1
```

- 服务端口：`32678`（安装向导可改）
- 数据目录：安装向导可选；卸载向导可选保留或删除

## 构建

```bash
# 1. 编译 Go 二进制（依赖 gosvg：内网 Gitea bluemink/gosvg，go.mod 的 replace 指向 ../gosvg）
cd source/go-src && go build -trimpath -ldflags "-s -w" -o ../app/bin/fnradio .

# 2. 打包 FPK（产物落 dist/，版本取自 source/manifest）
FNPACK_BIN=/path/to/fnpack python3 build_gradio.py

# 3. 提交前门禁（与 CI 同一份脚本）
python3 scripts/ci_gate.py --root . --skip-go --skip-fpk
```

- `source/` 为 FPK 打包树（manifest / cmd / config / wizard / app），`source/go-src/` 为 Go 源码
- 应用图标资产在 `icon/`（2048 母版 + 全槽位 + 生成脚本，蒙版用官方剖面 SavGol+PCHIP 精修管线）
- `build_gradio.py` 与 `extract_cover_assets.py` 全部使用相对路径 / 显式参数，不含任何主机绝对路径

## 发布门禁（CI）

仓库 `has_actions=true` 但**当前 Gitea 实例 runner 数 = 0**，workflow 不会自动触发。
因此门禁以本地可实跑脚本为准，`.gitea/workflows/ci.yml` 只是同一命令的 CI 声明：

| 关卡 | 脚本 | 检查内容 |
|------|------|----------|
| 脱敏 | `scripts/audit_repo.py` | 内网 IP / 口令 / token / 个人域名与绝对路径 / 私钥 / 远登工具 扫描 |
| 元信息 | 同上 | `manifest.version` ↔ `fpk.sha256` ↔ README 版本一致；图标槽位 `{0}` 在位 |
| 语法 | 同上 + `ci_gate.py` | Python `py_compile`、全部 `cmd/*`/`wizard/*` `bash -n`、前端 `node --check`、CSS 括号配平 |
| 打包树 | 同上 | 无 `__pycache__`/`.pyc`、无 `gosvg/` 克隆混入 |
| 一致性 | `ci_gate.py` | `manifest.checksum == MD5(app.tgz)`、`fpk.sha256 == SHA256(FPK)`、包内二进制敏感串 |
| Go | `ci_gate.py`（有 gosvg 时去掉 `--skip-go`） | `go vet` / `go test ./...` / `gofmt -l` |

> 依赖说明：`github.com/Blue-Mink/gosvg` 目前只存在于内网 Gitea（GitHub 侧为 404），
> `go.mod` 的 `replace => ../gosvg` 是本地重建二进制所需；该克隆含内网配置，**不入库**（已进 `.gitignore`）。
> 因此公开 CI 默认 `--skip-go`，如配置好内网凭据则须去掉该开关。

## 许可与致谢

- 本项目遵循 [MIT License](LICENSE) 许可证
- 上游：[moli-xia/global-radio](https://github.com/moli-xia/global-radio)（1.5.x 架构）与 radio-browser 社区电台数据
- 不包含任何电台直播流内容，版权归各自电台所有

---

<p align="center">如果觉得好用，顺手点个 ⭐ Star 支持一下！<br/>Made with ❤️ by <a href="https://github.com/Blue-Mink">Blue-Mink</a></p>
