package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/code"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/markdown"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"mattpocock-pm/internal/model"
)

var tabLabels = []string{"Tickets", "Map", "Spec", "Glossary", "ADRs", "Git"}

func (a *App) View(c *ui.Context) {
	a.syncTicketSelection()
	if a.CommentOpen {
		if ticket := a.ActiveTicket(); ticket == nil || ticket.Path != a.CommentTargetPath {
			a.CommentOpen = false
		}
	}
	theme.Apply(c)
	tk := theme.TokensOf(c)

	// Global keyboard refresh shortcuts (Ctrl+R / Cmd+R / F5).
	if c.Shortcut(ui.Ctrl, ui.KeyR) || c.Shortcut(ui.Cmd, ui.KeyR) || c.Shortcut(0, ui.KeyF5) {
		a.ReloadAll()
		feedback.ShowToast(c, feedback.ToastProps{Title: "已刷新", Type: feedback.ToastSuccess})
	}

	if a.PendingToast != "" {
		msg := a.PendingToast
		a.PendingToast = ""
		feedback.ShowToast(c, feedback.ToastProps{Title: msg, Type: feedback.ToastInfo})
	}

	root := ui.Column(c).Fill().Background(tk.BgLayout)
	root.Children(func() {
		a.topBar(c, tk)
		hairlineH(c, tk)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.projectSidebar(c, tk)
			hairlineV(c, tk)
			a.workspaceArea(c, tk)
		})
		a.commentModal(c, tk)
		feedback.ToastHost(c, feedback.ToastHostProps{})
	})
}

func (a *App) topBar(c *ui.Context, tk *theme.Tokens) {
	bar := ui.Row(c).Height(46).PaddingX(14).Gap(12).AlignItems(ui.Center).
		Background(tk.BgContainer).Shrink(0)
	bar.Children(func() {
		// Left: active project identity + optional tracker badge.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Children(func() {
			p := a.ActiveProject()
			if p == nil {
				ui.Text(c, "Matt Pocock PM").FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
			} else {
				ui.Text(c, p.Name).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine().Ellipsis("…")
				if p.Tracker != model.TrackerLocalMarkdown {
					display.Tag(c, string(p.Tracker), display.TagProps{
						Variant: display.TagOutlined,
						Color:   trackerTagColor(p.Tracker),
						Size:    theme.Small,
					})
				}
				if eff := a.ActiveEffort(); eff != nil {
					display.Tag(c, eff.Slug, display.TagProps{
						Variant: display.TagFilled,
						Color:   display.TagGray,
						Size:    theme.Small,
					})
				}
				if p.IsGit && p.GitBranch != "" {
					branchLabel := p.GitBranch
					if p.WorktreeCount > 1 {
						branchLabel = fmt.Sprintf("%s · %d wt", p.GitBranch, p.WorktreeCount)
					}
					brBtn := ui.ButtonBase(c.Key("top-git")).Label(branchLabel).Row().Height(22).PaddingX(7).Gap(4).
						AlignItems(ui.Center).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer)
					if a.ActiveTab == TabGit {
						brBtn.Background(tk.FillSecondary).TextColor(tk.Text)
					} else if brBtn.Hovered() {
						brBtn.Background(tk.FillTertiary).TextColor(tk.Text)
					} else {
						brBtn.Background(tk.FillQuaternary).TextColor(tk.TextSecondary)
					}
					brBtn.Children(func() {
						ui.Icon(c, lucide.GitBranch()).FontSize(12).Shrink(0)
						ui.Text(c, branchLabel).FontSize(11).MaxWidth(150).SingleLine().Ellipsis("…")
					})
					if brBtn.Clicked() {
						a.SetTab(TabGit)
					}
				}
			}
		})

		// Center: clean view switcher.
		if a.ActiveProject() != nil {
			selected := int(a.ActiveTab)
			action.Segmented(c, &selected, tabLabels, action.SegmentedProps{
				Size: theme.Small,
			})
			if ViewTab(selected) != a.ActiveTab {
				a.SetTab(ViewTab(selected))
			}
		}

		// Right: refresh & theme toggle.
		ui.Row(c).Gap(4).AlignItems(ui.Center).Justify(ui.End).Grow(1).Basis(0).Children(func() {
			refreshBtn := action.ActionIcon(c, lucide.RefreshCw(), action.ActionIconProps{
				Size:  theme.Small,
				Title: "刷新 (F5)",
			})
			if refreshBtn.Clicked() {
				a.ReloadAll()
				feedback.ShowToast(c, feedback.ToastProps{Title: "已刷新", Type: feedback.ToastSuccess})
			}

			themeIcon := lucide.Moon()
			themeTitle := "切换暗色"
			if tk.Dark {
				themeIcon = lucide.Sun()
				themeTitle = "切换亮色"
			}
			themeBtn := action.ActionIcon(c, themeIcon, action.ActionIconProps{
				Size:  theme.Small,
				Title: themeTitle,
			})
			if themeBtn.Clicked() {
				a.ToggleTheme(tk.Dark)
			}
		})
	})
}

func (a *App) projectSidebar(c *ui.Context, tk *theme.Tokens) {
	side := ui.Column(c).Width(228).Shrink(0).Background(tk.BgLayout).AlignItems(ui.Stretch)
	side.Children(func() {
		// Sidebar header.
		ui.Row(c).Height(38).PaddingX(12).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, "Projects").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary).Grow(1).SingleLine()

			addBtn := action.ActionIcon(c, lucide.FolderPlus(), action.ActionIconProps{
				Size:  theme.Small,
				Title: "添加项目",
			})
			if addBtn.Clicked() {
				a.TriggerAddProject()
			}

			scanBtn := action.ActionIcon(c, lucide.FolderSearch(), action.ActionIconProps{
				Size:  theme.Small,
				Title: "扫描父目录",
			})
			if scanBtn.Clicked() {
				a.TriggerScanParent()
			}
		})

		// Scrollable project list.
		layout.ScrollArea(c, layout.ScrollAreaProps{}, func() {
			ui.Column(c).Padding(4, 8, 12, 8).Gap(2).AlignItems(ui.Stretch).Children(func() {
				if len(a.Projects) == 0 {
					display.Empty(c, display.EmptyProps{
						Icon:  lucide.FolderOpen(),
						Title: "暂无项目",
						Action: func() {
							b := action.Button(c, "添加目录", action.ButtonProps{
								Variant: action.Primary,
								Size:    theme.Small,
							})
							if b.Clicked() {
								a.TriggerAddProject()
							}
						},
					})
					return
				}

				for i := range a.Projects {
					p := a.Projects[i]
					active := p.Root == a.SelectedProjectPath
					cProj := c.Key("proj:" + p.Root)

					row := ui.Row(cProj).Height(34).PaddingX(8).Gap(6).AlignItems(ui.Center).
						Radius(tk.BorderRadius).Cursor(ui.CursorPointer)
					hovered := row.Hovered()
					switch {
					case active && hovered:
						row.Background(tk.FillSecondary)
					case active, hovered:
						row.Background(tk.FillTertiary)
					}

					row.Children(func() {
						clickArea := ui.ButtonBase(cProj).Label(p.Name).Row().Grow(1).Basis(0).MinWidth(0).
							Gap(7).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
						textColor := tk.TextSecondary
						if active {
							textColor = tk.Text
						}
						clickArea.Children(func() {
							icon := lucide.Folder()
							if active {
								icon = lucide.FolderOpen()
							}
							ui.Icon(cProj, icon).FontSize(15).TextColor(textColor).Shrink(0)
							ui.Text(cProj, p.Name).FontSize(13).TextColor(textColor).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
							if p.Stats.Total > 0 {
								ui.Row(cProj).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
									if p.Stats.Frontier > 0 {
										ui.Box(cProj).Size(6, 6).Radius(3).Background(tk.Success)
									}
									ui.Text(cProj, fmt.Sprintf("%d/%d", p.Stats.Resolved, p.Stats.Total)).
										FontSize(11).FontFeatures("tnum").TextColor(tk.TextTertiary).SingleLine()
								})
							}
						})
						if clickArea.Clicked() {
							a.SelectProject(p.Root)
						}

						if hovered {
							rm := ui.ButtonBase(cProj.Key("rm")).Label("移除 "+p.Name).Size(20, 20).Radius(4).
								Center().Shrink(0).Cursor(ui.CursorPointer).TextColor(tk.TextTertiary)
							if rm.Hovered() {
								rm.Background(tk.FillSecondary).TextColor(tk.Error)
							}
							rm.Children(func() { ui.Icon(cProj, lucide.X()).FontSize(12) })
							if rm.Clicked() {
								a.RemoveProject(p.Root)
							}
						}
					})

					// Nested Effort list when the active Project has multiple Efforts.
					if active && len(p.Efforts) > 1 {
						ui.Column(cProj.Key("efforts")).Padding(2, 0, 4, 18).Gap(2).AlignItems(ui.Stretch).Children(func() {
							for j := range p.Efforts {
								eff := p.Efforts[j]
								effActive := eff.Slug == a.SelectedEffortSlug
								cEff := cProj.Key("eff:" + eff.Slug)
								eb := ui.ButtonBase(cEff).Label(eff.Slug).Row().Height(28).PaddingX(8).Gap(6).
									AlignItems(ui.Center).Justify(ui.Start).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer)
								if effActive {
									eb.Background(tk.FillTertiary)
								} else if eb.Hovered() {
									eb.Background(tk.FillQuaternary)
								}
								fg := tk.TextTertiary
								if effActive {
									fg = tk.Text
								}
								eb.Children(func() {
									ui.Icon(cEff, lucide.GitBranch()).FontSize(12).TextColor(fg).Shrink(0)
									ui.Text(cEff, eff.Slug).FontSize(12).TextColor(fg).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
									ui.Text(cEff, fmt.Sprintf("%d/%d", eff.Stats.Resolved, eff.Stats.Total)).
										FontSize(11).FontFeatures("tnum").TextColor(tk.TextQuaternary).SingleLine()
								})
								if eb.Clicked() {
									a.SelectEffort(eff.Slug)
								}
							}
						})
					}
				}
			})
		}).Grow(1).Basis(0).MinHeight(0)
	})
}

func (a *App) workspaceArea(c *ui.Context, tk *theme.Tokens) {
	p := a.ActiveProject()
	if p == nil {
		ui.Column(c).Grow(1).Basis(0).Center().Background(tk.BgContainer).Children(func() {
			display.Empty(c, display.EmptyProps{
				Icon:  lucide.FolderSearch(),
				Title: "选择或添加项目",
				Action: func() {
					ui.Row(c).Gap(8).Children(func() {
						b1 := action.Button(c, "添加项目", action.ButtonProps{Variant: action.Primary, Size: theme.Small})
						if b1.Clicked() {
							a.TriggerAddProject()
						}
						b2 := action.Button(c, "扫描父目录", action.ButtonProps{Variant: action.Default, Size: theme.Small})
						if b2.Clicked() {
							a.TriggerScanParent()
						}
					})
				},
			})
		})
		return
	}

	if p.Missing {
		ui.Column(c).Grow(1).Basis(0).Center().Background(tk.BgContainer).Children(func() {
			display.Empty(c, display.EmptyProps{
				Icon:  lucide.AlertTriangle(),
				Title: p.Root,
			})
		})
		return
	}

	showMiddle := a.ActiveTab == TabTickets ||
		a.ActiveTab == TabADRs ||
		a.ActiveTab == TabGit ||
		(a.ActiveTab == TabGlossary && len(p.Glossaries) > 1)

	ui.Row(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Stretch).Children(func() {
		if showMiddle {
			a.middlePane(c, tk, p)
			hairlineV(c, tk)
		}
		a.detailPane(c, tk, p)
	})
}

func (a *App) middlePane(c *ui.Context, tk *theme.Tokens, p *model.Project) {
	width := float32(332)
	if a.ActiveTab == TabGit {
		width = 360
	}
	pane := ui.Column(c).Width(width).Shrink(0).Background(tk.BgContainerSecondary).AlignItems(ui.Stretch)
	pane.Children(func() {
		switch a.ActiveTab {
		case TabTickets:
			a.ticketListPane(c, tk)
		case TabADRs:
			a.adrListPane(c, tk, p)
		case TabGlossary:
			a.glossaryListPane(c, tk, p)
		case TabGit:
			a.gitMiddlePane(c, tk)
		}
	})
}

func (a *App) ticketListPane(c *ui.Context, tk *theme.Tokens) {
	eff := a.ActiveEffort()
	if eff == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{
				Icon:  lucide.ListChecks(),
				Title: "无本地 .scratch/ Ticket",
			})
		})
		return
	}

	// Search + 5 filter chips.
	ui.Column(c).Padding(10, 10, 8, 10).Gap(8).Shrink(0).AlignItems(ui.Stretch).Children(func() {
		field.SearchBar(c, &a.SearchQuery, field.SearchBarProps{
			Placeholder: "搜索编号或标题",
			ShortKey:    "mod+k",
			Size:        theme.Small,
		})

		type chip struct {
			kind  FilterKind
			label string
			count int
		}
		chips := []chip{
			{FilterAll, "All", eff.Stats.Total},
			{FilterFrontier, "Frontier", eff.Stats.Frontier},
			{FilterBlocked, "Blocked", eff.Stats.Blocked},
			{FilterInProgress, "In Progress", eff.Stats.InProgress},
			{FilterResolved, "Resolved", eff.Stats.Resolved},
		}
		ui.Row(c).Wrap().Gap(4).Children(func() {
			for _, ch := range chips {
				active := a.Filter == ch.kind
				cb := ui.ButtonBase(c.Key("flt:" + ch.label)).Label(ch.label).Row().Height(24).PaddingX(8).Gap(4).
					AlignItems(ui.Center).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer)
				if active {
					cb.Background(tk.Primary).TextColor(tk.PrimaryForeground)
				} else if cb.Hovered() {
					cb.Background(tk.FillSecondary).TextColor(tk.Text)
				} else {
					cb.Background(tk.FillQuaternary).TextColor(tk.TextSecondary)
				}
				cb.Children(func() {
					ui.Text(c, ch.label).FontSize(11).FontWeight(500).SingleLine()
					ui.Text(c, fmt.Sprintf("%d", ch.count)).FontSize(11).FontFeatures("tnum").Opacity(0.75).SingleLine()
				})
				if cb.Clicked() {
					a.SetFilter(ch.kind)
				}
			}
		})
	})

	hairlineH(c, tk)

	filtered := a.FilteredTickets()
	if len(filtered) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{
				Icon:  lucide.ListChecks(),
				Title: "无匹配 Ticket",
			})
		})
		return
	}

	layout.ScrollArea(c, layout.ScrollAreaProps{State: &a.ListScroll}, func() {
		ui.Column(c).Padding(6, 8, 12, 8).Gap(3).AlignItems(ui.Stretch).Children(func() {
			for i := range filtered {
				item := filtered[i]
				selected := item.Path == a.SelectedTicketPath
				cItem := c.Key("tk:" + item.Path)

				card := ui.ButtonBase(cItem).Label(item.Title).Column().Padding(8, 10).Gap(5).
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
					// Row 1: #NN + Title + checklist progress.
					ui.Row(cItem).Gap(6).AlignItems(ui.Center).Children(func() {
						if item.NumLabel != "" {
							ui.Text(cItem, "#"+item.NumLabel).FontSize(12).FontWeight(600).
								FontFeatures("tnum").TextColor(tk.TextTertiary).Shrink(0).SingleLine()
						}
						titleColor := tk.Text
						if item.Derived == model.StateResolved && !selected {
							titleColor = tk.TextSecondary
						}
						ui.Text(cItem, item.Title).FontSize(13).FontWeight(500).TextColor(titleColor).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if item.ChecklistTotal > 0 {
							ui.Text(cItem, fmt.Sprintf("%d/%d", item.ChecklistDone, item.ChecklistTotal)).
								FontSize(11).FontFeatures("tnum").TextColor(tk.TextTertiary).Shrink(0).SingleLine()
						}
					})

					// Row 2: essential status/derived/type tags only.
					ui.Row(cItem).Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
						renderDerivedTag(cItem, item.Derived)
						if item.Type != "" {
							display.Tag(cItem, item.Type, display.TagProps{
								Variant: display.TagOutlined,
								Color:   decisionTypeColor(item.Type),
								Size:    theme.Small,
							})
						}
						if item.RawStatus != "" && !isRedundantRawStatus(item.Derived, item.CanonicalStatus) {
							display.Tag(cItem, item.RawStatus, display.TagProps{
								Variant: display.TagFilled,
								Color:   rawStatusColor(item.CanonicalStatus),
								Size:    theme.Small,
							})
						}
						if item.HasDanglingBlocker {
							display.Tag(cItem, "dangling", display.TagProps{
								Variant: display.TagFilled,
								Color:   display.TagError,
								Size:    theme.Small,
							})
						}
					})
				})

				if card.Clicked() {
					a.SelectTicket(item)
				}
			}
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) adrListPane(c *ui.Context, tk *theme.Tokens, p *model.Project) {
	if len(p.ADRs) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			display.Empty(c, display.EmptyProps{Icon: lucide.FileText(), Title: "无 ADR"})
		})
		return
	}
	active := a.ActiveADR()
	layout.ScrollArea(c, layout.ScrollAreaProps{}, func() {
		ui.Column(c).Padding(8).Gap(3).AlignItems(ui.Stretch).Children(func() {
			for i := range p.ADRs {
				doc := p.ADRs[i]
				selected := active != nil && doc.ID == active.ID
				cDoc := c.Key("adr:" + doc.ID)
				row := ui.ButtonBase(cDoc).Label(doc.Title).Row().Padding(9, 10).Gap(6).
					AlignItems(ui.Center).Justify(ui.Start).Radius(tk.BorderRadius).Cursor(ui.CursorPointer)
				if selected {
					row.Background(tk.BgElevated).Border(1, tk.PrimaryBorder)
				} else if row.Hovered() {
					row.Background(tk.FillTertiary).Border(1, ui.Color{})
				} else {
					row.Border(1, ui.Color{})
				}
				row.Children(func() {
					if prefix := adrPrefix(doc.RelPath); prefix != "" {
						ui.Text(cDoc, prefix).FontSize(12).FontWeight(600).FontFeatures("tnum").
							TextColor(tk.TextTertiary).Shrink(0).SingleLine()
					}
					ui.Text(cDoc, doc.Title).FontSize(13).FontWeight(500).TextColor(tk.Text).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					if doc.Context != "" {
						display.Tag(cDoc, doc.Context, display.TagProps{Variant: display.TagOutlined, Size: theme.Small})
					}
				})
				if row.Clicked() {
					a.SelectedADRID = doc.ID
					a.LinkedDoc = nil
					a.DetailScroll = ui.ScrollState{}
				}
			}
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) glossaryListPane(c *ui.Context, tk *theme.Tokens, p *model.Project) {
	active := a.ActiveGlossary()
	layout.ScrollArea(c, layout.ScrollAreaProps{}, func() {
		ui.Column(c).Padding(8).Gap(3).AlignItems(ui.Stretch).Children(func() {
			for i := range p.Glossaries {
				doc := p.Glossaries[i]
				selected := active != nil && doc.ID == active.ID
				cDoc := c.Key("gl:" + doc.ID)
				row := ui.ButtonBase(cDoc).Label(doc.Title).Column().Padding(8, 10).Gap(3).
					AlignItems(ui.Stretch).Radius(tk.BorderRadius).Cursor(ui.CursorPointer)
				if selected {
					row.Background(tk.BgElevated).Border(1, tk.PrimaryBorder)
				} else if row.Hovered() {
					row.Background(tk.FillTertiary).Border(1, ui.Color{})
				} else {
					row.Border(1, ui.Color{})
				}
				row.Children(func() {
					label := doc.Title
					if doc.Context != "" {
						label = doc.Context
					}
					ui.Text(cDoc, label).FontSize(13).FontWeight(500).TextColor(tk.Text).SingleLine().Ellipsis("…")
					ui.Text(cDoc, doc.RelPath).FontSize(11).TextColor(tk.TextTertiary).SingleLine().Ellipsis("…")
				})
				if row.Clicked() {
					a.SelectedGlossaryID = doc.ID
					a.LinkedDoc = nil
					a.DetailScroll = ui.ScrollState{}
				}
			}
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) detailPane(c *ui.Context, tk *theme.Tokens, p *model.Project) {
	pane := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Background(tk.BgContainer).AlignItems(ui.Stretch)
	pane.Children(func() {
		// Linked relative .md document takes priority with a Back button.
		if a.LinkedDoc != nil {
			a.docDetailView(c, tk, a.LinkedDoc, a.CanGoBack())
			return
		}

		switch a.ActiveTab {
		case TabTickets:
			ticket := a.ActiveTicket()
			if ticket == nil {
				ui.Column(c).Grow(1).Center().Children(func() {
					display.Empty(c, display.EmptyProps{Icon: lucide.ListChecks(), Title: "无 Ticket"})
				})
				return
			}
			a.ticketDetailView(c, tk, ticket)
		case TabMap:
			var doc *model.DomainDoc
			if eff := a.ActiveEffort(); eff != nil {
				doc = eff.MapDoc
			}
			if doc == nil {
				ui.Column(c).Grow(1).Center().Children(func() {
					display.Empty(c, display.EmptyProps{Icon: lucide.Map(), Title: "无 map.md"})
				})
				return
			}
			a.docDetailView(c, tk, doc, a.CanGoBack())
		case TabSpec:
			var doc *model.DomainDoc
			if eff := a.ActiveEffort(); eff != nil {
				doc = eff.SpecDoc
			}
			if doc == nil {
				ui.Column(c).Grow(1).Center().Children(func() {
					display.Empty(c, display.EmptyProps{Icon: lucide.FileText(), Title: "无 spec.md"})
				})
				return
			}
			a.docDetailView(c, tk, doc, a.CanGoBack())
		case TabGlossary:
			doc := a.ActiveGlossary()
			if doc == nil {
				ui.Column(c).Grow(1).Center().Children(func() {
					display.Empty(c, display.EmptyProps{Icon: lucide.BookOpen(), Title: "无 GLOSSARY.md"})
				})
				return
			}
			a.docDetailView(c, tk, doc, a.CanGoBack())
		case TabADRs:
			doc := a.ActiveADR()
			if doc == nil {
				ui.Column(c).Grow(1).Center().Children(func() {
					display.Empty(c, display.EmptyProps{Icon: lucide.FileText(), Title: "无 ADR"})
				})
				return
			}
			a.docDetailView(c, tk, doc, a.CanGoBack())
		case TabGit:
			a.gitDetailPane(c, tk)
		}
	})
}

func (a *App) ticketDetailView(c *ui.Context, tk *theme.Tokens, item *model.Ticket) {
	// Top compact meta bar.
	ui.Row(c).Height(42).PaddingX(16).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Children(func() {
			if a.CanGoBack() {
				a.backButton(c)
			}
			if item.NumLabel != "" {
				ui.Text(c, "#"+item.NumLabel).FontSize(13).FontWeight(600).FontFeatures("tnum").
					TextColor(tk.TextSecondary).SingleLine()
			}
			renderDerivedTag(c, item.Derived)
			if item.Type != "" {
				display.Tag(c, item.Type, display.TagProps{
					Variant: display.TagOutlined,
					Color:   decisionTypeColor(item.Type),
					Size:    theme.Small,
				})
			}
			if item.RawStatus != "" && !isRedundantRawStatus(item.Derived, item.CanonicalStatus) {
				display.Tag(c, item.RawStatus, display.TagProps{
					Variant: display.TagFilled,
					Color:   rawStatusColor(item.CanonicalStatus),
					Size:    theme.Small,
				})
			}
			if item.ChecklistTotal > 0 {
				display.Tag(c, fmt.Sprintf("%d/%d", item.ChecklistDone, item.ChecklistTotal), display.TagProps{
					Variant: display.TagOutlined,
					Color:   display.TagGray,
					Size:    theme.Small,
				})
			}
		})

		a.detailActions(c, item.Path, item)
	})

	// Clickable dependency strip (only when edges exist).
	if len(item.Blockers) > 0 || len(item.Blocks) > 0 {
		hairlineH(c, tk)
		ui.Row(c).Padding(8, 16).Gap(8).Wrap().AlignItems(ui.Center).Background(tk.BgContainerSecondary).Shrink(0).Children(func() {
			if len(item.Blockers) > 0 {
				ui.Text(c, "Blocked by").FontSize(11).FontWeight(600).TextColor(tk.TextTertiary).SingleLine()
				for _, b := range item.Blockers {
					a.depChip(c, tk, "by", b)
				}
			}
			if len(item.Blocks) > 0 {
				ui.Text(c, "Blocks").FontSize(11).FontWeight(600).TextColor(tk.TextTertiary).SingleLine()
				for _, b := range item.Blocks {
					a.depChip(c, tk, "to", b)
				}
			}
		})
	}

	hairlineH(c, tk)
	a.markdownBody(c, item.Path, item.Content)
}

func (a *App) docDetailView(c *ui.Context, tk *theme.Tokens, doc *model.DomainDoc, canGoBack bool) {
	ui.Row(c).Height(42).PaddingX(16).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Children(func() {
			if canGoBack {
				a.backButton(c)
			}
			ui.Text(c, doc.RelPath).FontSize(12).TextColor(tk.TextTertiary).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		})
		a.detailActions(c, doc.Path, nil)
	})
	hairlineH(c, tk)
	a.markdownBody(c, doc.Path, doc.Content)
}

// backButton renders the control that returns to the previous document or view.
func (a *App) backButton(c *ui.Context) {
	back := action.ActionIcon(c, lucide.ArrowLeft(), action.ActionIconProps{
		Size:  theme.Small,
		Title: "返回",
	})
	if back.Clicked() {
		a.GoBack()
	}
}

func (a *App) detailActions(c *ui.Context, absPath string, item *model.Ticket) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
		if item != nil && a.CanComment() {
			comment := action.ActionIcon(c, lucide.MessageSquare(), action.ActionIconProps{
				Size:  theme.Small,
				Title: "写评论",
			})
			if comment.Clicked() {
				a.OpenComment(item)
			}
		}
		if item != nil && a.LastComment != nil && a.LastComment.Path == item.Path && a.LastCommentRoot == a.SelectedProjectPath {
			undo := action.ActionIcon(c, lucide.Undo2(), action.ActionIconProps{
				Size:  theme.Small,
				Title: "撤销评论",
			})
			if undo.Clicked() {
				a.UndoLastComment()
			}
		}
		rawIcon := lucide.Code()
		rawTitle := "查看原文"
		if a.RawMode {
			rawIcon = lucide.FileText()
			rawTitle = "查看渲染"
		}
		rawBtn := action.ActionIcon(c, rawIcon, action.ActionIconProps{
			Size:   theme.Small,
			Active: a.RawMode,
			Title:  rawTitle,
		})
		if rawBtn.Clicked() {
			a.RawMode = !a.RawMode
		}
		action.CopyButton(c, absPath, action.CopyButtonProps{
			Size: theme.Small,
		})
	})
}

func (a *App) commentModal(c *ui.Context, tk *theme.Tokens) {
	ui.Modal(c, &a.CommentOpen, func() {
		item := a.ActiveTicket()
		if item == nil || item.Path != a.CommentTargetPath {
			a.CommentOpen = false
			return
		}
		ui.Column(c).Width(520).Gap(10).Children(func() {
			ui.Text(c, "添加评论").FontSize(16).FontWeight(600)
			ui.Text(c, item.FileName).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			if item.Derived == model.StateResolved {
				note := "该 Ticket 已关闭；评论不会改变它的状态。"
				if item.CanonicalStatus == "wontfix" {
					note = "该 Ticket 是 wontfix；评论不会重开它。"
				}
				ui.Text(c, note).FontSize(12).TextColor(tk.TextTertiary)
			}
			ui.TextArea(c, &a.CommentDraft).Label("评论").Placeholder("写点什么…").Width(520).Height(140).AutoFocus()
			if a.CommentError != "" {
				ui.Text(c, a.CommentError).FontSize(12).TextColor(tk.ErrorText)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if action.Button(c, "取消", action.ButtonProps{}).Clicked() {
					a.CloseComment()
				}
				if action.Button(c, "提交", action.ButtonProps{Variant: action.Primary}).Clicked() {
					a.SubmitComment()
				}
			})
		})
	})
}

func (a *App) depChip(c *ui.Context, tk *theme.Tokens, dir string, ref model.BlockerRef) {
	key := fmt.Sprintf("dep:%s:%d", dir, ref.Number)
	label := fmt.Sprintf("#%s %s", ref.NumLabel, ref.Title)
	b := ui.ButtonBase(c.Key(key)).Label(label).Row().Height(22).PaddingX(7).Gap(4).
		AlignItems(ui.Center).Radius(tk.BorderRadiusSM).Cursor(ui.CursorPointer)

	var bg, fg, border ui.Color
	switch {
	case ref.Dangling:
		bg, fg, border = tk.ErrorBg, tk.ErrorText, tk.ErrorBorder
	case ref.Resolved:
		bg, fg, border = tk.SuccessBg, tk.SuccessText, tk.SuccessBorder
	default:
		bg, fg, border = tk.WarningBg, tk.WarningText, tk.WarningBorder
	}
	b.Background(bg).Border(1, border).TextColor(fg)
	b.Children(func() {
		ui.Text(c, "#"+ref.NumLabel).FontSize(11).FontWeight(600).FontFeatures("tnum").SingleLine()
		if ref.Title != "" {
			ui.Text(c, ref.Title).FontSize(11).MaxWidth(150).SingleLine().Ellipsis("…")
		}
	})
	if b.Clicked() && !ref.Dangling {
		a.JumpToTicketNumber(ref.Number)
	}
}

func (a *App) markdownBody(c *ui.Context, filePath, content string) {
	layout.ScrollArea(c, layout.ScrollAreaProps{State: &a.DetailScroll}, func() {
		ui.Column(c.Key("body:"+filePath)).Padding(20, 26, 36, 26).AlignItems(ui.Stretch).Children(func() {
			if a.RawMode {
				code.Highlighter(c, content, code.HighlighterProps{
					Language:     "markdown",
					Variant:      code.Borderless,
					Wrap:         true,
					HideLanguage: true,
					NoCopy:       true,
					FontSize:     13,
				})
				return
			}
			markdown.Markdown(c, content, markdown.MarkdownProps{
				FontSize:       14,
				HeaderMultiple: 0.55,
				MarginMultiple: 1.3,
				LineHeight:     1.65,
				OnLink: func(url string) {
					a.HandleMarkdownLink(filePath, url)
				},
			})
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func renderDerivedTag(c *ui.Context, state model.DerivedState) {
	switch state {
	case model.StateFrontier:
		display.Tag(c, "Frontier", display.TagProps{
			Variant: display.TagFilled,
			Color:   display.TagSuccess,
			Size:    theme.Small,
			Icon:    lucide.Sparkles(),
		})
	case model.StateBlocked:
		display.Tag(c, "Blocked", display.TagProps{
			Variant: display.TagFilled,
			Color:   display.TagWarning,
			Size:    theme.Small,
			Icon:    lucide.Lock(),
		})
	case model.StateInProgress:
		display.Tag(c, "In Progress", display.TagProps{
			Variant: display.TagFilled,
			Color:   display.TagProcessing,
			Size:    theme.Small,
			Icon:    lucide.Clock(),
		})
	case model.StateResolved:
		display.Tag(c, "Resolved", display.TagProps{
			Variant: display.TagBorderless,
			Color:   display.TagGray,
			Size:    theme.Small,
			Icon:    lucide.CheckCircle2(),
		})
	}
}

func isRedundantRawStatus(d model.DerivedState, canonical string) bool {
	c := strings.ToLower(canonical)
	return (d == model.StateResolved && c == "resolved") ||
		(d == model.StateInProgress && c == "claimed")
}

func decisionTypeColor(t string) display.TagColor {
	switch t {
	case "research":
		return display.TagCyan
	case "prototype":
		return display.TagPurple
	case "grilling":
		return display.TagGeekblue
	case "task":
		return display.TagBlue
	default:
		return display.TagGray
	}
}

func rawStatusColor(canonical string) display.TagColor {
	switch canonical {
	case "ready-for-agent":
		return display.TagBlue
	case "ready-for-human":
		return display.TagOrange
	case "needs-triage":
		return display.TagGold
	case "needs-info":
		return display.TagVolcano
	case "wontfix":
		return display.TagGray
	default:
		return display.TagGray
	}
}

func trackerTagColor(k model.TrackerKind) display.TagColor {
	switch k {
	case model.TrackerGitHub:
		return display.TagGeekblue
	case model.TrackerGitLab:
		return display.TagOrange
	default:
		return display.TagGray
	}
}

func hairlineH(c *ui.Context, tk *theme.Tokens) {
	ui.Box(c).Height(1).FillWidth().Background(tk.BorderSecondary).Shrink(0)
}

func hairlineV(c *ui.Context, tk *theme.Tokens) {
	ui.Box(c).Width(1).Background(tk.BorderSecondary).Shrink(0)
}

func adrPrefix(relPath string) string {
	idx := strings.LastIndexByte(relPath, '/')
	base := relPath
	if idx >= 0 {
		base = relPath[idx+1:]
	}
	if dash := strings.IndexByte(base, '-'); dash > 0 && dash <= 6 {
		prefix := base[:dash]
		for _, r := range prefix {
			if r < '0' || r > '9' {
				return ""
			}
		}
		return prefix
	}
	return ""
}
