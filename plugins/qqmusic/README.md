# Cloudy · QQ 音乐

第三方音源插件 v1.5.1，使用 QQ 音乐网站及音乐服务的接口。运行时只需 Cloudy，无需另启服务。

## 试用

1. 在支持音源插件的 Cloudy 中打开「设置 › 插件 › 添加插件…」，选择 ZIP 文件或含有 `plugin.json` 的文件夹。
2. 在左上方把当前音源切换到「QQ 音乐」。首页显示精选歌单，排行榜使用 Cloudy 的独立入口。也可以搜索「尘埃 王菲」，试播《是名王菲》专辑里的版本。曲库和权限会随地区、账号和时间变化。
3. 从侧栏下方或「设置 › 账号」登录 QQ 音乐。直接用手机 QQ 扫描 Cloudy 里的二维码，在手机确认后自动进入账号。这版仅支持手机 QQ 扫码。
4. 登录后，在左侧栏查看「我喜欢」、自建歌单和收藏歌单。平台未返回收藏歌单时，已加载的自建歌单仍会保留。登录后还可以读取每日推荐、私人 FM、个性化歌单、收藏专辑和 QQ 音乐的云端最近播放记录。
5. 在「设置 › 播放 › 播放音质」选择音质。各平台共用这一行，按当前音源显示可选档位，分别记住选择。游客请求标准音质，登录后可请求标准、高品质或无损。平台未授予所选音质时，依次尝试较低的档位并显示实际音质。试听地址不会用于播放整首歌曲。

Cloudy 1.5.5-preview.4 可安装插件。原生扫码框、切换音源、个人曲库和音质选择需要支持多音源账号及二维码图片的 Cloudy 版本。

## 功能和限制

- 在左下角点击昵称，选择「我的主页」。打开主页后读取本人的关注数和粉丝数，与头像和昵称一起显示。数据暂时不可用时仍可浏览和搜索歌单。[主页接口参考](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/user.py)。
- 首页使用原生歌单分类，个人推荐、精品和各分类由 QQ 音乐分别返回。搜索联想可以直达歌手和专辑，歌手页支持按发行时间翻页查看歌曲及专辑。主搜索接口受限时，网页搜索可能只给出少量结果。
- 账号栏显示平台确认的有效会员，具体歌曲的播放权益由平台逐首判断。歌曲百科会显示艺人、专辑、制作人员、语种、曲风、其他版本、相似歌曲和相关歌单，仅显示平台返回的资料。喜欢人数取自当前录音的统计。
- 歌词使用 QQ 提供的明文 LRC，有可用译文、罗马音和逐字时间时一并返回。「其他来源逐字歌词」可以按歌曲 MID 查找 AMLL，再由播放器核对正文和时间，保留匹配的译文。暂不提供下载和 Hi-Res。
- 歌曲、专辑和歌单使用 Cloudy 原生评论区，显示最新、热评及平台附带的回复。登录后能读取本人点赞状态，支持发表评论、点赞、取消点赞及二次确认后删除本人的评论。页面按类型与编号区分，参考 QQMusicApi 的[评论模型](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/models/comment.py)和[评论请求](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/comment.py)。
- 发表评论、删除或点赞会改动当前 QQ 音乐账号。仅在平台确认归属或当前会话刚刚发布时提供删除操作。提交结果不明时请先刷新核实，插件不会自动重发。写操作仅经过模拟服务验证。
- 支持查看关注的歌手、查询歌手关注状态、关注和取消关注。插件会读取 QQ 最近播放，不会上报新的播放记录。
- 「播客」从 QQ 音乐的公开搜索结果中筛选经平台确认的人声音频专辑。分集按平台顺序分页，每页最多 50 集。个人节目列表只包含收藏专辑中明确标注为人声音频的项目，未标注类型的项目仍可在收藏专辑里查看。
- 插件提供喜欢和取消喜欢歌曲、创建或重命名或删除自建歌单、增删歌单歌曲、收藏或取消收藏歌单和专辑的接口。具体可见操作取决于 Cloudy 的支持。执行这些操作会修改当前 QQ 音乐账号，不影响其他音源。修改自建歌单前会重新核实归属，不能把系统歌单当作普通歌单修改。一次最多增删 100 首歌。
- 在普通自建歌单的「…」菜单中可以调整顺序。提交前会重新读取整张歌单，核对目录和歌曲编号。曲目缺失、编号重复、数量对不上时不会提交。提交后会回读平台顺序，无法确认时请先刷新。真实账号仅用于读取检查，排序写入已用模拟服务验证。
- 扫码需要配套版的 `host.signInPrompt({qrImage})` 和 `host.secrets`。保存账号 ID、会话密钥、登录类型和平台提供的收藏歌单标识。登录会话只用于 `u.y.qq.com` 的音乐服务和 `c.y.qq.com` 的关注歌手列表、评论提交和点赞接口。携带会话的请求不跟随重定向，不会将会话传给音频 CDN。退出登录会清除保存的会话。
- 收藏歌单优先使用 QQ 音乐登录或账号资料返回的标识。只有缺少标识时，才会向 `c6.y.qq.com` 发送本人的账号编号查询公开资料，不附带 Cookie。该查询失败不会清除原有登录。

## 开发

会员字段与歌单分类分别参考 [QQMusicApi 的会员信息说明](https://github.com/L-1124/QQMusicApi/issues/257) 和 [music-lib 的 QQ 歌单接口](https://github.com/guohuiyuan/music-lib/blob/main/qq/playlist.go)。
歌曲百科、喜欢人数和歌单排序参考 QQMusicApi 的[歌曲资料接口](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/song.py)和[歌单接口](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/songlist.py)。

从本目录执行 `node --test test/source.test.mjs` 可运行离线测试。账号写入测试使用模拟服务，不会改动真实账号。安装包根目录包含 `plugin.json`、`index.js`、`README.md` 和 `LICENSE`。请勿加入任何个人账号数据。

参考 [Cloudy 插件规范](https://github.com/nya-owo/cloudy/blob/main/docs/plugins.zh-CN.md)、[官方网易云插件](https://github.com/nya-owo/cloudy-netease) 和 [MyGo Music QQ 音乐插件](https://github.com/Lorpaves/mygo-music-qqmusic) 的接口用法。歌单收藏接口参考 [QQMusicPortable 接口说明](https://github.com/LanKin862/QQMusicPortable)，关注歌手列表和评论操作参考 [QQMusicApi](https://github.com/jsososo/QQMusicApi)，最近播放、关注状态、收藏专辑和歌单名称更新参考 [Kanade QQ 音乐接口说明](https://github.com/Hollowden/Personal-Kanade/blob/main/docs/qqmusic-api.md)。采用 AGPL-3.0 许可证。本插件与腾讯及 QQ 音乐无隶属关系。


扫码模块改编自 [Lorpaves/mygo-music-qqmusic 的 auth-qq.js](https://github.com/Lorpaves/mygo-music-qqmusic/blob/478c5c0949b13d7aa0a0ef441fd40a1390886603/auth-qq.js)，源自 [Amamiya23/mygo-music-qq-plugin](https://github.com/Amamiya23/mygo-music-qq-plugin)，沿用 AGPL-3.0。2026-12-19 修改了原生二维码显示、授权范围、取消处理和账号校验，仅在本机和平台之间完成登录。同日参考该插件的个人音乐库和推荐接口，适配了 Cloudy 的原生歌单、每日推荐和私人 FM。
