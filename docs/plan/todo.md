## feat

- [x] 优化前端 tool 调用使用的icon
- [x] 前端当前是单页应该，应该有办法修改成某种高级应用？后续还需要增加设置页，可以管理模型、管理 Video Collection 等。
- [x] Video Collection 独立持久化，观看历史关联 Video Collection；设置页支持管理，删除时同步清理历史。
- [ ] 参考monorepo，优化下当前db的连接方式
- [x] server，当前dto的命名非常随意， 需要优化下
- [ ] service层其实也没什么好测试的，直接依赖repository就好了
```
type videoCollectionRepository interface {
	List(context.Context) ([]dao.VideoCollection, error)
	Create(context.Context, string, string) (*dao.VideoCollection, error)
	Update(context.Context, uint64, string, string) (*dao.VideoCollection, error)
	Delete(context.Context, uint64) error
}

type videoViewHistoryDeleter interface {
	DeleteByVideoCollection(context.Context, uint64) error
}

type VideoCollectionService struct {
	repo         videoCollectionRepository
	history      videoViewHistoryDeleter
	transactions transactor
}
```
service直接依赖repository就行了
- [ ] 当前视频是直接从文件io读取，返回返回前端，这样肯定不合理，需要调研业界的常规方式
