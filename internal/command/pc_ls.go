// Plan C Rev 3 / GREEN — pc-ls
// CmdPcLs 直接实现；resolveLsTarget 与 renderLsList 拆出可测试 pure 函数。
package command

import (
	"fmt"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
)

// resolveLsTarget 把 path 转为 fileId：
//   "/" → "-11"（个人云根）
//   非根 → 调 pc.AppFileInfoByPath；非目录返回 error
func resolveLsTarget(pc *cloudpan.PanClient, path string) (string, error) {
	if path == "" || path == "/" {
		return "-11", nil
	}
	info, aerr := pc.AppFileInfoByPath(0, path)
	if aerr != nil {
		return "", fmt.Errorf("pc-ls 解析路径 %q 失败: %w", path, aerr)
	}
	if !info.IsFolder {
		return "", fmt.Errorf("%s 不是目录", path)
	}
	return info.FileId, nil
}

// renderLsList 把 file list 渲染为 TSV 行；dirMarker 在列尾。
// 返回 []string（每行一元素），易于测试断言。
func renderLsList(list cloudpan.AppFileList) []string {
	var lines []string
	for _, f := range list {
		lines = append(lines, fmt.Sprintf("%s\t%s\t%s", f.FileId, f.FileName, dirMarker(f.IsFolder)))
	}
	return lines
}

func CmdPcLs() cli.Command {
	return cli.Command{
		Name:  "pc-ls",
		Usage: "[PC 模式] 列目录（AppLogin 临时登录，不持久化）",
		Flags: []cli.Flag{
			cli.StringFlag{Name: "username,u", Usage: "天翼账号（或 CLOUD189_USERNAME env）"},
			cli.StringFlag{Name: "password,p", Usage: "密码（优先用 env 避免 shell history）"},
			cli.StringFlag{Name: "password-file", Usage: "密码文件（一行，纯文本）"},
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
			folderId, err := resolveLsTarget(pc, path)
			if err != nil {
				return err
			}
			list, aerr := pc.AppGetAllFileList(&cloudpan.AppFileListParam{
				FamilyId: 0, FileId: folderId,
				OrderBy: cloudpan.OrderByTime, OrderSort: cloudpan.OrderDesc,
				PageSize: 200,
			})
			if aerr != nil {
				return fmt.Errorf("pc-ls 列目录失败: %w", aerr)
			}
			for _, line := range renderLsList(list.FileList) {
				fmt.Println(line)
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
