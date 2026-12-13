Sub2API 2.28.0

新增活动中心和指定模型折扣卡。管理员可设置邀请奖励、消费奖励，也可以直接发卡。详见[活动规则](https://github.com/Even1997/sub2api/blob/v2.28.0/docs/model-campaigns.md)。

- 邀请活动使用独立活动码，仅活动期间注册的账号可填写。好友充值并通过 QQ 群核验后，按邀请人数发卡。
- 消费活动按当天或指定天数累计符合条件的余额消费，达标自动发卡并生效。每周期每档只发一次。
- 手动发卡可按 UID 或邮箱选择用户，无需创建活动。每张手动激活的卡只可激活一次，有效时间内可多次使用。多张卡命中同一模型时，按最优惠的折扣结算，不叠加。
- 用量记录展示折后输入、输出和缓存价格。版本菜单、更新检查、回退和安装脚本统一使用 [Even1997/sub2api](https://github.com/Even1997/sub2api)。

**旧版首次切换**：若旧版仍指向其他仓库，请先备份数据库和配置，再按部署方式手动升级一次。启动时自动执行数据库迁移 403–406。

- Linux 脚本安装：`curl -fsSL https://raw.githubusercontent.com/Even1997/sub2api/v2.28.0/deploy/install.sh | sudo bash -s -- upgrade -v v2.28.0`
- Docker Compose：将网关服务的镜像改为 `ghcr.io/even1997/sub2api:2.28.0`，在部署目录执行 `docker compose up -d`。后续升级请更新镜像标签并重建容器。
- 手动安装：从下方下载对应系统和架构的压缩包，按 `checksums.txt` 核对 SHA-256 后替换程序并重启服务。

本次发布提供网关程序与容器镜像，不附带独立自动重登运行包。
