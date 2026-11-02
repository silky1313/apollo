- [ ] 能否从monorepo中获取一些经验，优化当前项目的docker compose组织方式，编译方式等等.....
- [ ] 当前视频是直接从文件io读取，返回返回前端，这样肯定不合理，需要调研业界的常规方式
- [ ] 当前只有一章video_view_history表，collectionName就存在这张表里，这样有很多问题，
      比如删除一个collection，重启服务，video_view_history就会有很多旧的历史记录
      所以最好整两张表，每次启动的时候都需要看是否需要更新collection表和video_view_history表
- [ ] 优化前端 tool 调用使用的icon
- [ ] 前端当前是单页应该，应该有办法修改成某种高级应用？
- [ ] 当前计算续播位置有点鸡肋，positionSec完全可以替代resumeSec
- [ ] 感觉这个方法`export function applyChatStreamEvent(messages: ChatMessage[], event: ChatStreamEvent): ChatMessage[]`可以高强度优化
- [ ] agent 和 web能否共享某些东西，比如sse协议层的定制
