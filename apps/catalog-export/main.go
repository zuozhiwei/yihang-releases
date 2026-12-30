// Command catalog-export prepares the course database for the desktop bundle.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"allstack/internal/offlinecatalog"
)

func main() {
	source := flag.String("db", "", "只读的服务端数据库路径，省略时使用内置课程")
	output := flag.String("out", "", "新建的离线课程数据库路径")
	flag.Parse()
	if *output == "" || flag.NArg() != 0 {
		log.Fatal("请用 -out 指定一个尚不存在的离线课程数据库文件。")
	}
	batch, err := offlinecatalog.Export(context.Background(), *source, *output)
	if err != nil {
		log.Fatal(err)
	}
	questions := 0
	for _, task := range batch.Upserts["tasks"] {
		questions += len(task.Quiz)
	}
	fmt.Printf("离线课程 v%d，%d 个阶段、%d 关、%d 节课、%d 题、%d 个项目，已写入 %s\n",
		batch.ToVersion, len(batch.Upserts["stages"]), len(batch.Upserts["tasks"]),
		len(batch.Upserts["courses"]), questions, len(batch.Upserts["projects"]), *output)
}
