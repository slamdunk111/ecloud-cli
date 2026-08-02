// Plan C Rev 3 / Commit C — pc-mv 完整实现
// 含 --yes 强制门禁、前置 ParentId 记录、移后验证、失败回滚。
package command

import (
	"fmt"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
)

// executeMove 业务核心：
//  1. 前置取 src 名字 + 父目录 ID
//  2. 调 pc.AppMoveFile([src], dest)
//  3. 移后调 pc.AppGetAllFileList(dest) 断言 src 出现在 dest
//  4. 任意失败：尝试回滚（再调 AppMoveFile 回原父目录），并返回带上下文的 error
//
// 拆出来便于测试；测试覆盖：
//   - 移后 listFiles 失败 → 回滚
//   - 移后 listFiles 找不到 src → 回滚
//   - 完整 happy path（需要真实 httptest mock；不在本批）
func executeMove(pc *cloudpan.PanClient, src, dest string) error {
	srcInfo, aerr := pc.AppGetBasicFileInfo(&cloudpan.AppGetFileInfoParam{
		FamilyId: 0, FileId: src,
	})
	if aerr != nil {
		return fmt.Errorf("pc-mv 源 %s 不存在: %w", src, aerr)
	}
	originalParent := srcInfo.ParentId
	if originalParent == "" {
		return fmt.Errorf("pc-mv 源 %s 无 ParentId（API 返回异常，放弃以防丢数据）", src)
	}

	if _, aerr := pc.AppMoveFile([]string{src}, dest); aerr != nil {
		return fmt.Errorf("pc-mv 移动失败: %w", aerr)
	}

	destList, aerr := pc.AppGetAllFileList(&cloudpan.AppFileListParam{
		FamilyId: 0, FileId: dest,
	})
	if aerr != nil {
		// 试图回滚；回滚失败也 wrap 进 error，由 caller 决定如何处理
		if _, rerr := pc.AppMoveFile([]string{src}, originalParent); rerr != nil {
			return fmt.Errorf("pc-mv 验证目标目录失败: %w（回滚也失败: %v）", aerr, rerr)
		}
		return fmt.Errorf("pc-mv 验证目标目录失败: %w（已尝试回滚到 %s）", aerr, originalParent)
	}
	found := false
	for _, f := range destList.FileList {
		if f.FileId == src {
			found = true
			break
		}
	}
	if !found {
		if _, rerr := pc.AppMoveFile([]string{src}, originalParent); rerr != nil {
			return fmt.Errorf("pc-mv 移动后 %s 未出现在目标 %s（回滚也失败: %v）",
				src, dest, rerr)
		}
		return fmt.Errorf("pc-mv 移动后 %s 未出现在目标 %s（已尝试回滚到 %s）",
			src, dest, originalParent)
	}
	fmt.Printf("OK: %s (%s) -> %s\n", src, srcInfo.FileName, dest)
	return nil
}

func CmdPcMv() cli.Command {
	return cli.Command{
		Name:  "pc-mv",
		Usage: "[PC 模式] 移动文件/文件夹（移后验证 + --yes 强制门禁）",
		Flags: []cli.Flag{
			cli.StringFlag{Name: "username,u", Usage: "天翼账号"},
			cli.StringFlag{Name: "password,p", Usage: "密码"},
			cli.StringFlag{Name: "password-file", Usage: "密码文件"},
			cli.BoolFlag{Name: "yes,y", Usage: "跳过确认（非交互环境必传）"},
		},
		Action: func(c *cli.Context) error {
			if c.NArg() < 2 {
				return fmt.Errorf("usage: pc-mv <src_file_id> <dest_folder_id> [--yes]")
			}
			src := c.Args().Get(0)
			dest := c.Args().Get(1)

			if err := confirmYes(c, fmt.Sprintf("移动 %s 到 %s", src, dest)); err != nil {
				return err
			}

			pc, err := loginPC(c)
			if err != nil {
				return err
			}
			return executeMove(pc, src, dest)
		},
	}
}
