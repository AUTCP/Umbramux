# 开发状态与已知问题 — Umbramux v1.0.0

- **当前版本**：`Umbramux v1.0.0`（`20270101`）
- **更新时间**：`2027-01-01 UTC`
- **下次计划发布**：`2027-01-10`（约 10 天后；除非出现重大安全事故，否则不发布临时修复版本）

Umbramux 目前仍处于**早期公开测试阶段**，以下为当前尚未完善或存在缺陷的部分：

1. **终端交互与翻译混乱**：SSH 终端界面的翻译与操作逻辑目前仍不符合直觉，较为杂乱。
2. **大量新功能尚未实测**：包括与 AI 配合复制粘贴的命令行权限是否足够、可操作范围、多主机控制、节点定制以及主机／节点订阅等功能，目前均处于打磨阶段，尚未经过充分测试。
3. **命令行 MCP 等接口问题较多**：CLI 的 MCP 及相关接口仍存在不少问题，且完全没有进行过实际环境测试。
4. **节点本身与 AI 联动未完成**：虽然已提供简单快速的节点搭建方式，但节点本身仍有不少问题，与 AI 的完整配合流程也尚未落地。
5. **部分功能异常与默认指纹风险**：仍有部分功能无法正常运行，且许多节点默认值未经实测——例如当前的默认伪装目标网站仍然是 `microsoft.com`，这几乎必然成为明显特征。
6. **域名检测、动态回退与 443 端口复用未完成**：应有的域名检测功能，以及除静态 HTML 之外支持 Go 或 Python 响应的伪装回退尚未完工；端口管理器也不够直观；443 端口复用与面板挂载仍在打磨中。通过 443 端口同时承载面板、代理协议与订阅、彻底消除高位端口特征是最理想的方案，但工程实现难度确实很高。
7. **VPS 评分盲区与特殊网络环境**：虽然 VPS 风险评分机制已经实现，但目前仅对 VLESS + Vision + REALITY（VVR）等协议适配较好，无法覆盖本身已被精准识别的高特征协议（例如 Shadowsocks 在这里并不会被计分，但这并不代表它安全，只是评分体系目前还无法做到全场景兜底）。此外，部分地区的“墙中墙”以及无法使用自有域名的场景也尚未解决。
8. **纯 UI 自定义配置与多用户管理未完成**：目前尚不支持完全脱离命令行、直接在 Web UI 中粘贴配置文件或直接运行自定义内核（如原生 Xray 可执行文件）来创建节点；多用户管理也存在问题。最初设计时曾考虑如何支撑数十万级用户，但现阶段基础能力尚未打牢，对实际用户形态也仍在摸索中。这些问题本身并不算难，主要受限于开发周期与 AI Token 预算。

## 当前使用建议

如果你现在就想上手体验，**强烈建议仅使用「基础节点搭建」和「自建 Docker Debian / Ubuntu 沙盒」两项功能**。其余功能仍在持续开发与测试中。

由于开发时间与 Token 资源有限，目前无法做到尽善尽美，请提前做好心理准备——使用过程中随时可能碰壁。**如果遇到异常，大概率不是你的操作问题，而是项目本身还没有做好。**

---

# Development Status & Known Limitations — Umbramux v1.0.0

- **Current Version**: `Umbramux v1.0.0` (`20270101`)
- **Updated**: `2027-01-01 UTC`
- **Next Planned Release**: `2027-01-10` (roughly 10 days from launch; no interim patch releases unless a critical security incident occurs)

Umbramux is currently in **early public testing**. Below is an honest list of known issues and unfinished areas:

1. **Terminal (SSH / CLI) UX & Translations**: Terminal translations and menu/interaction flows are still messy and unintuitive.
2. **Untested New Features**: Many newly added capabilities have not been properly tested yet—including AI copy-paste CLI command permissions and operational boundaries, multi-host management, custom node provisioning, and host/node subscription features. All of these are still under active refinement.
3. **CLI & MCP Interfaces**: The CLI MCP and related automation interfaces still have numerous issues and have not been tested in real-world setups.
4. **Node Provisioning & AI Integration**: While quick node setup is available, nodes themselves still have rough edges and full integration with AI workflows is not finished yet.
5. **Broken Defaults & Fingerprint Risks**: Some features do not work reliably yet, and many default node settings remain untested. For instance, the default decoy/camouflage target is still `microsoft.com`, which is an obvious, easily fingerprinted default.
6. **Domain Checks, Dynamic Fallbacks & Port 443 Multiplexing**: Planned domain verification checks and dynamic camouflage fallbacks beyond static HTML (such as Go or Python backends) are unfinished. The Port Manager is not intuitive enough, and Port 443 multiplexing with panel hosting is still being polished. Running the panel, proxy protocols, and subscriptions together on Port 443 without exposing high-port fingerprints is the ideal setup, but it is genuinely difficult to engineer reliably.
7. **VPS Scoring Blind Spots & Strict Regional Networks**: The VPS exposure scoring system is implemented, but it currently aligns well only with modern protocols such as VLESS-Vision-REALITY (VVR). It does not cover protocols that are already heavily fingerprinted and accurately detected—for example, Shadowsocks is not scored here despite its high fingerprint risk. This shows the scoring model cannot yet guarantee universal coverage. In addition, strict sub-national/regional firewalls and environments where users cannot use their own domains remain unresolved.
8. **UI-Only Custom Configs, Raw Binaries & Multi-User Management**: The Web UI does not yet support deploying fully custom nodes purely by pasting a raw config file or running a standalone binary (such as raw Xray) without using the CLI. Multi-user management is also incomplete—the initial design aimed to scale to hundreds of thousands of users, yet the fundamentals are still unfinished and real-world user scenarios are still being worked out. None of this is fundamentally difficult, but development time and AI token budgets are real constraints.

## Current Recommendation

If you want to try Umbramux right now, I strongly recommend sticking to **basic node deployment** and **self-hosted Docker Debian / Ubuntu sandboxes**. Everything else is still under active development and testing.

Please set your expectations accordingly: you will likely run into snags or broken features. **If something fails, it is very likely not your fault—the project simply isn't finished yet.**
