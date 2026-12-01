package uiapp

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/code"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"mattpocock-pm/internal/model"
)

// gitContentUnavailableTitle marks a preview whose content is not stored locally.
// The read-only boundary forbids fetching it, so the pane names the state instead
// of showing an empty diff.
const gitContentUnavailableTitle = "内容未保存在本地"

func (a *App) gitMiddlePane(c *ui.Context, tk *theme.Tokens) {
	a.EnsureGitLoaded()
	if !a.GitRepo.IsGit {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{
				Icon:  lucide.FolderGit2(),
				Title: "非 Git 仓库",
			})
		})
		return
	}

	// Compact Worktrees section.
	a.worktreeSection(c, tk)
	hairlineH(c, tk)

	wt := a.ActiveWorktree()
	dirtyCount := 0
	if wt != nil {
		dirtyCount = wt.DirtyCount
	}

	// Sub-view switcher (Logs / Status / Branches) + optional search/ref controls.
	ui.Column(c).Padding(8, 10, 8, 10).Gap(7).Shrink(0).AlignItems(ui.Stretch).Children(func() {
		type subChip struct {
			view  GitSubView
			label string
			count int
		}
		chips := []subChip{
			{GitViewLogs, "Logs", len(a.GitCommits)},
			{GitViewStatus, "Status", dirtyCount},
			{GitViewBranches, "Branches", len(a.GitRepo.Branches)},
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, ch := range chips {
				active := a.GitSubView == ch.view
				b := ui.ButtonBase(c.Key("gsub:"+ch.label)).Label(ch.label).Row().Height(24).PaddingX(8).Gap(4).
					AlignItems(ui.Center).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer)
				if active {
					b.Background(tk.Primary).TextColor(tk.PrimaryForeground)
				} else if b.Hovered() {
					b.Background(tk.FillSecondary).TextColor(tk.Text)
				} else {
					b.Background(tk.FillQuaternary).TextColor(tk.TextSecondary)
				}
				b.Children(func() {
					ui.Text(c, ch.label).FontSize(11).FontWeight(500).SingleLine()
					ui.Text(c, fmt.Sprintf("%d", ch.count)).FontSize(11).FontFeatures("tnum").Opacity(0.75).SingleLine()
				})
				if b.Clicked() {
					a.SetGitSubView(ch.view)
				}
			}

			ui.Box(c).Grow(1)

			// Scope toggle when in Logs: HEAD vs All Refs (or clear active branch filter).
			if a.GitSubView == GitViewLogs {
				refLabel := "HEAD"
				nextRef := "--all"
				activeScope := false
				switch a.GitLogRef {
				case "":
					refLabel = "HEAD"
					nextRef = "--all"
				case "--all":
					refLabel = "All Refs"
					nextRef = ""
					activeScope = true
				default:
					refLabel = a.GitLogRef
					nextRef = ""
					activeScope = true
				}
				sb := ui.ButtonBase(c.Key("gref")).Label(refLabel).Row().Height(24).PaddingX(7).Gap(4).
					AlignItems(ui.Center).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer)
				if activeScope {
					sb.Background(tk.InfoBg).Border(1, tk.InfoBorder).TextColor(tk.InfoText)
				} else if sb.Hovered() {
					sb.Background(tk.FillSecondary).TextColor(tk.Text)
				} else {
					sb.Background(tk.FillQuaternary).TextColor(tk.TextSecondary)
				}
				sb.Children(func() {
					ui.Text(c, refLabel).FontSize(11).MaxWidth(100).SingleLine().Ellipsis("…")
					if a.GitLogRef != "" && a.GitLogRef != "--all" {
						ui.Icon(c, lucide.X()).FontSize(11)
					}
				})
				if sb.Clicked() {
					a.SetGitLogRef(nextRef)
				}
			}
		})

		if a.GitSubView != GitViewStatus {
			placeholder := "搜索 commit / 作者 / ref"
			if a.GitSubView == GitViewBranches {
				placeholder = "搜索分支"
			}
			field.SearchBar(c, &a.GitSearchQuery, field.SearchBarProps{
				Placeholder: placeholder,
				Size:        theme.Small,
			})
		}
	})

	hairlineH(c, tk)

	switch a.GitSubView {
	case GitViewLogs:
		a.gitLogsList(c, tk)
	case GitViewStatus:
		a.gitStatusList(c, tk, wt)
	case GitViewBranches:
		a.gitBranchesList(c, tk)
	}
}

func (a *App) worktreeSection(c *ui.Context, tk *theme.Tokens) {
	wts := a.GitRepo.Worktrees
	if len(wts) == 0 {
		return
	}
	ui.Column(c).Padding(8, 10).Gap(4).Shrink(0).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.Layers()).FontSize(12).TextColor(tk.TextTertiary)
			ui.Text(c, "Worktrees").FontSize(11).FontWeight(600).TextColor(tk.TextTertiary).SingleLine()
			ui.Text(c, fmt.Sprintf("%d", len(wts))).FontSize(11).FontFeatures("tnum").TextColor(tk.TextQuaternary).SingleLine()
		})

		renderList := func() {
			ui.Column(c).Gap(4).AlignItems(ui.Stretch).Children(func() {
				for i := range wts {
					wt := wts[i]
					active := wt.Path == a.SelectedWorktreePath
					cWT := c.Key("wt:" + wt.Path)

					label := wt.Branch
					if label == "" {
						if wt.Detached {
							label = "detached @" + wt.ShortHead
						} else {
							label = wt.Name
						}
					}

					row := ui.ButtonBase(cWT).Label(label).Column().Padding(6, 8).Gap(3).
						AlignItems(ui.Stretch).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer)
					switch {
					case active:
						row.Background(tk.BgElevated).Border(1, tk.PrimaryBorder)
					case row.Hovered():
						row.Background(tk.FillTertiary).Border(1, ui.Color{})
					default:
						row.Border(1, ui.Color{})
					}

					row.Children(func() {
						ui.Row(cWT).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(cWT, lucide.GitBranch()).FontSize(13).TextColor(tk.TextSecondary).Shrink(0)
							ui.Text(cWT, label).FontSize(12).FontWeight(500).TextColor(tk.Text).
								SingleLine().Ellipsis("…").Grow(1).MinWidth(0)

							if wt.IsMain && len(wts) > 1 {
								display.Tag(cWT, "main", display.TagProps{Variant: display.TagOutlined, Size: theme.Small})
							}
							if wt.Locked {
								display.Tag(cWT, "locked", display.TagProps{Variant: display.TagFilled, Color: display.TagWarning, Size: theme.Small})
							}
							if wt.Prunable {
								display.Tag(cWT, "prunable", display.TagProps{Variant: display.TagFilled, Color: display.TagError, Size: theme.Small})
							}

							if wt.DirtyCount == 0 {
								ui.Box(cWT).Size(6, 6).Radius(3).Background(tk.Success).Shrink(0)
							} else {
								display.Tag(cWT, fmt.Sprintf("~%d", wt.DirtyCount), display.TagProps{
									Variant: display.TagFilled,
									Color:   display.TagWarning,
									Size:    theme.Small,
								})
							}
						})
						if !wt.IsMain {
							ui.Text(cWT, wt.Path).FontSize(11).TextColor(tk.TextTertiary).SingleLine().Ellipsis("…")
						}
					})

					if row.Clicked() {
						a.SelectWorktree(wt.Path)
					}
				}
			})
		}

		if len(wts) > 4 {
			layout.ScrollArea(c, layout.ScrollAreaProps{}, renderList).Height(196)
		} else {
			renderList()
		}
	})
}

func (a *App) gitLogsList(c *ui.Context, tk *theme.Tokens) {
	commits := a.FilteredGitCommits()
	if len(commits) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{Icon: lucide.History(), Title: "暂无提交"})
		})
		return
	}

	layout.ScrollArea(c, layout.ScrollAreaProps{State: &a.ListScroll}, func() {
		ui.Column(c).Padding(6, 8, 12, 8).Gap(3).AlignItems(ui.Stretch).Children(func() {
			for i := range commits {
				cm := commits[i]
				selected := cm.Hash == a.SelectedCommitHash || cm.ShortHash == a.SelectedCommitHash
				cCM := c.Key("cm:" + cm.Hash)

				card := ui.ButtonBase(cCM).Label(cm.ShortHash + " " + cm.Subject).Column().Padding(8, 10).Gap(4).
					AlignItems(ui.Stretch).Radius(tk.BorderRadius).Cursor(ui.CursorPointer)
				switch {
				case selected:
					card.Background(tk.BgElevated).Border(1, tk.PrimaryBorder)
				case card.Hovered():
					card.Background(tk.FillTertiary).Border(1, ui.Color{})
				default:
					card.Border(1, ui.Color{})
				}

				card.Children(func() {
					// Row 1: short hash + merge icon + relative date.
					ui.Row(cCM).Gap(6).AlignItems(ui.Center).Children(func() {
						if len(cm.Parents) > 1 {
							ui.Icon(cCM, lucide.GitMerge()).FontSize(12).TextColor(tk.Purple).Shrink(0)
						}
						ui.Text(cCM, cm.ShortHash).FontSize(11).FontWeight(600).FontFeatures("tnum").
							TextColor(tk.InfoText).Shrink(0).SingleLine()
						ui.Text(cCM, cm.Author).FontSize(11).TextColor(tk.TextTertiary).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						ui.Text(cCM, cm.RelativeDate).FontSize(11).TextColor(tk.TextQuaternary).Shrink(0).SingleLine()
					})

					// Row 2: subject.
					ui.Text(cCM, cm.Subject).FontSize(13).FontWeight(500).TextColor(tk.Text).
						SingleLine().Ellipsis("…")

					// Optional Row 3: refs pills (max 2 + overflow counter).
					if len(cm.Refs) > 0 {
						ui.Row(cCM).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
							shown := min(len(cm.Refs), 2)
							for _, ref := range cm.Refs[:shown] {
								display.Tag(cCM, ref, display.TagProps{
									Variant: display.TagFilled,
									Color:   refTagColor(ref),
									Size:    theme.Small,
								})
							}
							if len(cm.Refs) > shown {
								display.Tag(cCM, fmt.Sprintf("+%d", len(cm.Refs)-shown), display.TagProps{
									Variant: display.TagOutlined,
									Color:   display.TagGray,
									Size:    theme.Small,
								})
							}
						})
					}
				})

				if card.Clicked() {
					a.SelectCommit(cm.Hash)
				}
			}
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) gitStatusList(c *ui.Context, tk *theme.Tokens, wt *model.GitWorktree) {
	if wt == nil || len(wt.Changes) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{Icon: lucide.CheckCircle2(), Title: "工作区干净"})
		})
		return
	}

	active := a.ActiveChange()
	layout.ScrollArea(c, layout.ScrollAreaProps{State: &a.ListScroll}, func() {
		ui.Column(c).Padding(6, 8, 12, 8).Gap(3).AlignItems(ui.Stretch).Children(func() {
			for i := range wt.Changes {
				ch := wt.Changes[i]
				selected := active != nil && ch.Path == active.Path
				cCh := c.Key("ch:" + ch.Path)

				row := ui.ButtonBase(cCh).Label(ch.Path).Row().Padding(8, 10).Gap(8).
					AlignItems(ui.Center).Justify(ui.Start).Radius(tk.BorderRadius).Cursor(ui.CursorPointer)
				switch {
				case selected:
					row.Background(tk.BgElevated).Border(1, tk.PrimaryBorder)
				case row.Hovered():
					row.Background(tk.FillTertiary).Border(1, ui.Color{})
				default:
					row.Border(1, ui.Color{})
				}

				row.Children(func() {
					display.Tag(cCh, strings.TrimSpace(ch.Code), display.TagProps{
						Variant: display.TagFilled,
						Color:   fileStatusColor(ch.Kind),
						Size:    theme.Small,
					})
					ui.Text(cCh, ch.Path).FontSize(12).TextColor(tk.Text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					if ch.Staged {
						ui.Box(cCh).Size(6, 6).Radius(3).Background(tk.Success).Shrink(0)
					}
				})

				if row.Clicked() {
					a.SelectChange(ch.Path)
				}
			}
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) gitBranchesList(c *ui.Context, tk *theme.Tokens) {
	branches := a.FilteredGitBranches()
	if len(branches) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{Icon: lucide.GitBranch(), Title: "无分支"})
		})
		return
	}

	layout.ScrollArea(c, layout.ScrollAreaProps{State: &a.ListScroll}, func() {
		ui.Column(c).Padding(6, 8, 12, 8).Gap(3).AlignItems(ui.Stretch).Children(func() {
			for i := range branches {
				br := branches[i]
				selected := br.Name == a.SelectedBranchName || (a.SelectedBranchName == "" && br.Current)
				cBr := c.Key("br:" + br.Name)

				card := ui.ButtonBase(cBr).Label(br.Name).Column().Padding(8, 10).Gap(4).
					AlignItems(ui.Stretch).Radius(tk.BorderRadius).Cursor(ui.CursorPointer)
				switch {
				case selected:
					card.Background(tk.BgElevated).Border(1, tk.PrimaryBorder)
				case card.Hovered():
					card.Background(tk.FillTertiary).Border(1, ui.Color{})
				default:
					card.Border(1, ui.Color{})
				}

				card.Children(func() {
					ui.Row(cBr).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(cBr, lucide.GitBranch()).FontSize(13).TextColor(tk.TextSecondary).Shrink(0)
						ui.Text(cBr, br.Name).FontSize(12).FontWeight(600).TextColor(tk.Text).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if br.Current {
							display.Tag(cBr, "HEAD", display.TagProps{Variant: display.TagFilled, Color: display.TagSuccess, Size: theme.Small})
						} else if br.WorktreePath != "" {
							display.Tag(cBr, "wt", display.TagProps{Variant: display.TagFilled, Color: display.TagCyan, Size: theme.Small})
						}
					})
					ui.Row(cBr).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(cBr, br.ShortHash).FontSize(11).FontFeatures("tnum").TextColor(tk.InfoText).Shrink(0).SingleLine()
						ui.Text(cBr, br.Subject).FontSize(11).TextColor(tk.TextTertiary).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						ui.Text(cBr, br.RelativeDate).FontSize(11).TextColor(tk.TextQuaternary).Shrink(0).SingleLine()
					})
				})

				if card.Clicked() {
					a.SelectBranch(br)
				}
			}
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) gitDetailPane(c *ui.Context, tk *theme.Tokens) {
	a.EnsureGitLoaded()
	if !a.GitRepo.IsGit {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{Icon: lucide.FolderGit2(), Title: "非 Git 仓库"})
		})
		return
	}

	if a.GitSubView == GitViewStatus {
		a.gitChangeDetail(c, tk)
		return
	}
	a.gitCommitDetailView(c, tk)
}

func (a *App) gitCommitDetailView(c *ui.Context, tk *theme.Tokens) {
	detail, status := a.ActiveCommitDetailState()
	if status != gitDetailReady {
		icon := lucide.GitCommitHorizontal()
		title := "选择提交查看详情"
		if status == gitDetailUnavailable {
			icon = lucide.CloudOff()
			title = gitContentUnavailableTitle
		}
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{Icon: icon, Title: title})
		})
		return
	}

	// Compact top meta bar.
	ui.Row(c).Height(42).PaddingX(16).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Children(func() {
			ui.Icon(c, lucide.GitCommitHorizontal()).FontSize(15).TextColor(tk.InfoText).Shrink(0)
			ui.Text(c, detail.ShortHash).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(tk.Text).SingleLine()
			ui.Text(c, detail.Author).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
			ui.Text(c, formatISODate(detail.DateISO)).FontSize(12).FontFeatures("tnum").TextColor(tk.TextTertiary).SingleLine()

			if a.GitSubView == GitViewBranches && a.SelectedBranchName != "" {
				logBtn := action.Button(c, "查看分支 Logs", action.ButtonProps{
					Variant: action.Filled,
					Size:    theme.Small,
				})
				if logBtn.Clicked() {
					a.OpenBranchLogs(a.SelectedBranchName)
				}
			}
		})

		ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			if len(detail.Files) > 0 {
				allExpanded := a.AllCommitFilesExpanded(detail)
				title := "展开全部 Diff"
				if allExpanded {
					title = "折叠全部 Diff"
				}
				diffBtn := action.ActionIcon(c, lucide.FileDiff(), action.ActionIconProps{
					Size:   theme.Small,
					Active: allExpanded,
					Title:  title,
				})
				if diffBtn.Clicked() {
					a.ToggleAllCommitFiles(detail)
				}
			}
			action.CopyButton(c, detail.Hash, action.CopyButtonProps{Size: theme.Small})
		})
	})

	// Refs + clickable parent commit chips.
	if len(detail.Refs) > 0 || len(detail.Parents) > 0 {
		hairlineH(c, tk)
		ui.Row(c).Padding(7, 16).Gap(6).Wrap().AlignItems(ui.Center).Background(tk.BgContainerSecondary).Shrink(0).Children(func() {
			for _, ref := range detail.Refs {
				display.Tag(c, ref, display.TagProps{
					Variant: display.TagFilled,
					Color:   refTagColor(ref),
					Size:    theme.Small,
				})
			}
			if len(detail.Parents) > 0 {
				ui.Text(c, "Parents").FontSize(11).FontWeight(600).TextColor(tk.TextTertiary).SingleLine()
				for _, parent := range detail.Parents {
					short := parent
					if len(short) > 7 {
						short = short[:7]
					}
					pb := ui.ButtonBase(c.Key("par:"+parent)).Label("Parent " + short).Row().Height(22).PaddingX(7).
						AlignItems(ui.Center).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer).
						Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).TextColor(tk.TextSecondary)
					if pb.Hovered() {
						pb.Background(tk.FillSecondary).TextColor(tk.Text)
					}
					pb.Children(func() {
						ui.Text(c, short).FontSize(11).FontFeatures("tnum").SingleLine()
					})
					if pb.Clicked() {
						a.SelectCommit(parent)
					}
				}
			}
		})
	}

	hairlineH(c, tk)

	layout.ScrollArea(c, layout.ScrollAreaProps{State: &a.DetailScroll}, func() {
		ui.Column(c.Key("cdetail:"+detail.Hash)).Padding(18, 24, 36, 24).Gap(14).AlignItems(ui.Stretch).Children(func() {
			// Commit message.
			ui.Column(c).Gap(6).AlignItems(ui.Stretch).Children(func() {
				ui.Text(c, detail.Subject).FontSize(17).FontWeight(600).TextColor(tk.Text)
				if detail.Body != "" {
					ui.Text(c, detail.Body).FontSize(13).TextColor(tk.TextSecondary)
				}
			})

			// Changed files list with inline click-to-expand diff per file.
			if len(detail.Files) > 0 {
				ui.Column(c).Radius(tk.BorderRadius).
					Background(tk.BgContainerSecondary).Border(1, tk.BorderSecondary).Clip().AlignItems(ui.Stretch).Children(func() {
					ui.Row(c).Height(34).PaddingX(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("Files · %d", len(detail.Files))).FontSize(11).FontWeight(600).
							FontFeatures("tnum").TextColor(tk.TextTertiary).SingleLine()
					})

					for _, f := range detail.Files {
						expanded := a.IsCommitFileExpanded(detail.Hash, f.Path)
						fileKey := "cf:" + detail.Hash + ":" + f.Path

						ui.Column(c.Key(fileKey)).AlignItems(ui.Stretch).Children(func() {
							hairlineH(c, tk)

							displayPath := f.Path
							if f.OldPath != "" && f.OldPath != f.Path {
								displayPath = f.OldPath + " -> " + f.Path
							}

							row := ui.ButtonBase(c.Key("row")).Label(f.Path).Row().Height(32).PaddingX(10).Gap(8).
								AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
							if expanded {
								row.Background(tk.FillQuaternary)
							} else if row.Hovered() {
								row.Background(tk.FillTertiary)
							}

							row.Children(func() {
								chev := lucide.ChevronRight()
								if expanded {
									chev = lucide.ChevronDown()
								}
								ui.Icon(c, chev).FontSize(13).TextColor(tk.TextTertiary).Shrink(0)
								ui.Text(c, displayPath).FontSize(12).TextColor(tk.Text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
								ui.Row(c).Gap(6).Shrink(0).Children(func() {
									if f.Added != "" && f.Added != "0" {
										ui.Text(c, "+"+f.Added).FontSize(11).FontFeatures("tnum").TextColor(tk.SuccessText).SingleLine()
									}
									if f.Deleted != "" && f.Deleted != "0" {
										ui.Text(c, "-"+f.Deleted).FontSize(11).FontFeatures("tnum").TextColor(tk.ErrorText).SingleLine()
									}
								})
							})

							if row.Clicked() {
								a.ToggleCommitFile(detail.Hash, f.Path)
							}

							if expanded {
								hairlineH(c, tk)
								diff := a.CommitFileDiff(detail.Hash, f)
								ui.Column(c.Key("diff")).Background(tk.BgContainer).Padding(8, 12).AlignItems(ui.Stretch).Children(func() {
									if diff.unavailable {
										ui.Text(c, gitContentUnavailableTitle).FontSize(12).TextColor(tk.TextTertiary)
										return
									}
									if strings.TrimSpace(diff.content) == "" {
										ui.Text(c, "无文本差异").FontSize(12).TextColor(tk.TextTertiary)
										return
									}
									code.Highlighter(c, diff.content, code.HighlighterProps{
										Language:     "diff",
										Variant:      code.Borderless,
										Wrap:         true,
										HideLanguage: true,
										NoCopy:       true,
										FontSize:     12,
									})
								})
							}
						})
					}
				})
			}
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) gitChangeDetail(c *ui.Context, tk *theme.Tokens) {
	wt := a.ActiveWorktree()
	ch := a.ActiveChange()
	if wt == nil || ch == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{Icon: lucide.CheckCircle2(), Title: "工作区干净"})
		})
		return
	}

	absPath := filepath.Join(wt.Path, filepath.FromSlash(ch.Path))
	diff := a.ActiveFileDiff(*ch)

	ui.Row(c).Height(42).PaddingX(16).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Children(func() {
			display.Tag(c, ch.Kind, display.TagProps{
				Variant: display.TagFilled,
				Color:   fileStatusColor(ch.Kind),
				Size:    theme.Small,
			})
			ui.Text(c, ch.Path).FontSize(12).TextColor(tk.TextSecondary).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		})
		action.CopyButton(c, absPath, action.CopyButtonProps{Size: theme.Small})
	})

	hairlineH(c, tk)

	layout.ScrollArea(c, layout.ScrollAreaProps{State: &a.DetailScroll}, func() {
		ui.Column(c.Key("fdiff:"+ch.Path)).Padding(16, 20, 32, 20).AlignItems(ui.Stretch).Children(func() {
			if diff.unavailable {
				display.Empty(c, display.EmptyProps{Icon: lucide.CloudOff(), Title: gitContentUnavailableTitle})
				return
			}
			if strings.TrimSpace(diff.content) == "" {
				display.Empty(c, display.EmptyProps{Icon: lucide.FileDiff(), Title: "无文本差异"})
				return
			}
			code.Highlighter(c, diff.content, code.HighlighterProps{
				Language:     diff.lang,
				Variant:      code.Borderless,
				Wrap:         true,
				HideLanguage: true,
				NoCopy:       true,
				FontSize:     12,
			})
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func refTagColor(ref string) display.TagColor {
	switch {
	case strings.HasPrefix(ref, "HEAD"):
		return display.TagSuccess
	case strings.HasPrefix(ref, "tag:"):
		return display.TagGold
	case strings.Contains(ref, "/"):
		return display.TagCyan
	default:
		return display.TagBlue
	}
}

func fileStatusColor(kind string) display.TagColor {
	switch kind {
	case "added":
		return display.TagSuccess
	case "deleted":
		return display.TagError
	case "untracked":
		return display.TagPurple
	case "conflict":
		return display.TagRed
	case "renamed":
		return display.TagCyan
	default:
		return display.TagWarning
	}
}

func formatISODate(iso string) string {
	if len(iso) >= 16 {
		return strings.Replace(iso[:16], "T", " ", 1)
	}
	return iso
}
