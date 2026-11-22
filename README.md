# 世界之声 fnradio

<p align="center">
  <img src="icon/slots/icon_256.png" width="128" alt="世界之声"/>
</p>

<p align="center"><strong>飞牛 fnOS 原生在线电台应用</strong> · Go 单二进制，无 Docker、无 Python 依赖，前端内嵌，安装即用。</p>

## 功能

- 电台搜索 / 播放 / 收藏 / 历史 / 主题切换 / 多语言界面
- 首页多分组：快速入口、流派、年代、国家/地区、语言、手动添加；组内长按拖动排序
- 多镜像数据源 + 中国电台社区接口，列表带连通状态圆点（绿可连 / 橙不稳 / 黄失败 / 灰待检）
- 直播流代理回退 + 可开关的科学加速代理（HTTP/HTTPS/SOCKS，失效自动回退）
- 打通飞牛音乐：电台同步进「歌单」，与「飞牛音源扩展」可共存（socket 链式接入，配置互不删除）
- 移动端适配、安装/卸载向导，桌面入口走飞牛统一网关 `/app/fnradio/`

## 安装

从 FnDepot 商店搜索「世界之声」，或手动安装 Release 的 FPK：

```bash
appcenter-cli install-fpk fnradio-<版本>-fnos-{amd64|arm64}.fpk --volume 1
```

当前版本 **v0.0.63**，同时提供 x86-64（amd64）与 ARM64（arm64）两个原生包。服务端口 `32610`（安装向导可改）；卸载向导可选保留或删除数据。

在线数据源/版本清单可选：设置环境变量 `FNRADIO_CONFIG_URL` 指向裸文件根地址；不设则用内置清单（离线可用）。

## 构建

```bash
cd source/go-src && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o ../app/bin/fnradio .
# arm64: GOARCH=arm64 同上，manifest platform 改 arm 后分别打包
FNPACK_BIN=/path/to/fnpack python3 build_gradio.py
python3 scripts/ci_gate.py --root .
```

`source/` 为打包树，`source/go-src/` 为 Go 源码，`icon/` 为图标资产。封面由自研 Go SVG 渲染器 gosvg 绘制。

## 许可与致谢

本项目遵循 [MIT License](LICENSE)。电台数据来自 radio-browser 社区与公开合集；不含任何直播流内容，版权归各电台所有。

---

<p align="center">如果觉得好用，顺手点个 ⭐ Star 支持一下！<br/>Made with ❤️ by <a href="https://github.com/Blue-Mink">Blue-Mink</a></p>
