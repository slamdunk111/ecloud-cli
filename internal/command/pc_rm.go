// Plan C 扩展 / pc-rm — 删除文件/文件夹（PC 端协议）
// 与 pc-mv / pc-ls 同风格：bypass SetupUserByCookie，不持久化；
// AppDeleteFile 走 PC 端协议；移后调 AppGetAllFileList(parent) 断言文件已消失在 parent 下。
package command

import (
	"fmt"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
)

// executeRemove 业务核心：
//  1. 前置取 src 的 ParentId 与 FileName
//  2. 调 pc.AppDeleteFile([src])
//  3. 移后调 pc.AppGetAllFileList(parent) 断言 src 不再出现
//  4. 失败返回带上下文的 error（删除在云盘侧是不可逆的，没有 rollback 余地）
func executeRemove(pc *cloudpan.PanClient, src string) error {
	srcInfo, aerr := pc.AppGetBasicFileInfo(&cloudpan.AppGetFileInfoParam{
		FamilyId: 0, FileId: src,
	})
	if aerr != nil {
		return fmt.Errorf("pc-rm 源 %s 不存在: %w", src, aerr)
	}
	parent := srcInfo.ParentId
	srcName := srcInfo.FileName
	if parent == "" {
		return fmt.Errorf("pc-rm 源 %s 无 ParentId（API 返回异常，放弃以防误删）", src)
	}

	ok, aerr := pc.AppDeleteFile([]string{src})
	if aerr != nil {
		return fmt.Errorf("pc-rm 删除失败: %w", aerr)
	}
	if !ok {
		return fmt.Errorf("pc-rm 删除返回 false（API 不报具体错误，文件可能仍存在）")
	}

	// 移后断言：列 parent 看 srcId 是否仍在
	// 注意：删除是逻辑删除，文件会进回收站 24h，
	// 但同一个 parent 下不应再出现原 srcId。
	parentList, aerr := pc.AppGetAllFileList(&cloudpan.AppFileListParam{
		FamilyId: 0, FileId: parent,
	})
	if aerr != nil {
		return fmt.Errorf("pc-rm 验证父目录失败（删除已发出）: %w", aerr)
	}
	for _, f := range parentList.FileList {
		if f.FileId == src {
			return fmt.Errorf("pc-rm 删除后 %s 仍出现在父目录 %s（删除可能失败）",
				src, parent)
		}
	}
	fmt.Printf("OK: deleted %s (%s) from %s\n", src, srcName, parent)
	return nil
}

func CmdPcRm() cli.Command {
	return cli.Command{
		Name:  "pc-rm",
		Usage: "[PC 模式] 删除文件/文件夹（不可逆，--yes 强制门禁；删除后文件进回收站 24h）",
		Flags: []cli.Flag{
			cli.StringFlag{Name: "username,u", Usage: "天翼账号"},
			cli.StringFlag{Name: "password,p", Usage: "密码"},
			cli.StringFlag{Name: "password-file", Usage: "密码文件"},
			cli.BoolFlag{Name: "yes,y", Usage: "跳过确认（非交互环境必传）"},
		},
		Action: func(c *cli.Context) error {
			if c.NArg() < 1 {
				return fmt.Errorf("usage: pc-rm <file_id> [--yes]")
			}
			src := c.Args().Get(0)

			if err := confirmYes(c, fmt.Sprintf("删除 %s（不可逆）", src)); err != nil {
				return err
			}

			pc, err := loginPC(c)
			if err != nil {
				return err
			}
			return executeRemove(pc, src)
		},
	}
}
