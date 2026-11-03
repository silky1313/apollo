## feat

- [x] 优化前端 tool 调用使用的icon
- [x] 前端当前是单页应该，应该有办法修改成某种高级应用？后续还需要增加设置页，可以管理模型，管理collectio等等......
- [ ] 当前只有一章video_view_history表，collectionName就存在这张表里，这样有很多问题，
  ```
  比如删除一个collection，重启服务，video_view_history就会有很多旧的历史记录
  所以最好整两张表，每次启动的时候都需要看是否需要更新collection表和video_view_history表

  这个最好是再提供一个设置页，设置页里面可以配置collection
  ```

- [ ] 当前视频是直接从文件io读取，返回返回前端，这样肯定不合理，需要调研业界的常规方式
