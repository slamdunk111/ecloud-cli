// Plan C Rev 3 / GREEN scaffolding — pc-ls + dirMarker
// 注意：本文件是为让 RED 测试可编译+断言级失败而存在的最小实现；
// 真实 GREEN 实现会在 Commit B 替换（保留 dirMarker 与 CmdPcLs 签名）。
package command

import (
	"fmt"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
)

func CmdPcLs() cli.Command {
	return cli.Command{
		Name:  "pc-ls",
		Usage: "[PC 模式] 列目录（AppLogin 临时登录，不持久化）",
		Flags: []cli.Flag{
			cli.StringFlag{Name: "username,u", Usage: "天翼账号"},
			cli.StringFlag{Name: "password,p", Usage: "密码"},
			cli.StringFlag{Name: "password-file", Usage: "密码文件"},
		},
		Action: func(c *cli.Context) error {
			pc, err := loginPC(c)
			if err != nil {
				return err
			}
			path := c.Args().First()
			if path == "" {
				path = "/"
			}
			var folderId string
			if path == "/" {
				folderId = "-11"
			} else {
				info, aerr := pc.AppFileInfoByPath(0, path)
				if aerr != nil {
					return fmt.Errorf("pc-ls 解析路径 %q 失败: %w", path, aerr)
				}
				if !info.IsFolder {
					return fmt.Errorf("%s 不是目录", path)
				}
				folderId = info.FileId
			}
			list, aerr := pc.AppGetAllFileList(&cloudpan.AppFileListParam{
				FamilyId: 0, FileId: folderId,
				OrderBy: cloudpan.OrderByTime, OrderSort: cloudpan.OrderDesc,
				PageSize: 200,
			})
			if aerr != nil {
				return fmt.Errorf("pc-ls 列目录失败: %w", aerr)
			}
			for _, f := range list.FileList {
				fmt.Printf("%s\t%s\t%s\n", f.FileId, f.FileName, dirMarker(f.IsFolder))
			}
			return nil
		},
	}
}

func dirMarker(isFolder bool) string {
	if isFolder {
		return "/"
	}
	return ""
}
