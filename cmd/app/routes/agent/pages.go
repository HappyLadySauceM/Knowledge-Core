package agent

import (
	"context"
	"fmt"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
)

type pageQuery struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision,omitempty"`
}
type pageUpload struct {
	NoIndex        *bool  `json:"no_index,omitempty"`
	ID             string `json:"id,omitempty"`
	Version        int64  `json:"version,omitempty"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Layout         string `json:"layout"`
	Format         string `json:"format"`
	Source         string `json:"source,omitempty"`
	AssetID        string `json:"source_asset_id,omitempty"`
	SEOTitle       string `json:"seo_title,omitempty"`
	SEODescription string `json:"seo_description,omitempty"`
}

func (a *access) pageTools(s *mcp.Server) {
	c := a.Content
	o := content.PageOwner{Org: a.site, Actor: a.t.Actor}
	add(s, a, "read", "list_builtin_pages", "内置页面目录。用 url 绑定，edit_id 用于 get_page、update_page 和 publish_page，首次 version=0，固定 slug 为 _links。Markdown 独立行 {{friends}} 展示实时友链与申请表。", func(ctx context.Context, _ struct{}) (any, error) {
		return []map[string]string{{"label": "首页", "url": "/"}, {"label": "归档", "url": "/archives"}, {"label": "分类", "url": "/categories"}, {"label": "标签", "url": "/tags"}, {"label": "搜索", "url": "/search"}, {"label": "友链", "url": "/links", "edit_id": content.LinksPageID}, {"label": "订阅", "url": "/rss.xml"}, {"label": "站点地图", "url": "/sitemap.xml"}}, nil
	})
	add(s, a, "read", "list_pages", "查看页面列表与发布状态", func(ctx context.Context, _ struct{}) (any, error) { return c.Pages(ctx, o, "") })
	add(s, a, "read", "get_page", "获取页面源码，revision 省略时读取最新草稿", func(ctx context.Context, p pageQuery) (any, error) { return c.Page(ctx, o, p.ID, p.Revision) })
	add(s, a, "read", "page_revisions", "查询页面历史版本", func(ctx context.Context, p struct {
		ID string `json:"id"`
	}) (any, error) {
		if p.ID == "" {
			return nil, content.ErrInvalid
		}
		return c.Pages(ctx, o, p.ID)
	})
	add(s, a, "read", "preview_page", "返回指定版本的预览地址，仅已登录的站主可打开", func(ctx context.Context, p pageQuery) (any, error) {
		v, e := c.Page(ctx, o, p.ID, p.Revision)
		if e != nil {
			return nil, e
		}
		return toolResult{map[string]string{"path": fmt.Sprintf("/admin/pages/%s?preview=%d", v.ID, v.Revision)}, v}, nil
	})
	for _, action := range []string{"create", "update"} {
		add(s, a, "pages", action+"_page", "保存草稿。format 选 html、markdown 或 bundle（ZIP 项目，source 填 asset:附件ID），首页大屏 home-hero 还可选 hero-link（source 填已发布页面 ID），layout 选 site 或 standalone。更新需 id 和 version。传 source 或已上传的 UTF-8 source_asset_id（需 read），上限 512 KiB", func(ctx context.Context, p pageUpload) (any, error) {
			if p.AssetID != "" {
				if p.Source != "" || !a.t.Allows("read") {
					return nil, content.ErrForbidden
				}
				meta, r, e := a.Media.Open(ctx, o.Actor, o.Org, p.AssetID, false)
				if e != nil {
					return nil, e
				}
				defer r.Close()
				if meta.Size > 512<<10 {
					return nil, content.ErrInvalid
				}
				data, e := io.ReadAll(io.LimitReader(r, 512<<10+1))
				if e != nil {
					return nil, e
				}
				p.Source = string(data)
			}
			v, e := c.ChangePage(ctx, o, action, content.PageChange{ID: p.ID, Version: p.Version}, content.PageInput{NoIndex: p.NoIndex, Title: p.Title, Slug: p.Slug, Layout: p.Layout, Format: p.Format, Source: p.Source, SEOTitle: p.SEOTitle, SEODescription: p.SEODescription})
			response := v
			response.Source = ""
			return toolResult{response, v}, e
		})
	}
	for _, op := range []struct{ scope, name, action, desc string }{
		{"pages", "reset_page", "reset", "恢复内置示例为新草稿，需另行发布"},
		{"pages", "restore_page", "restore", "将 revision 恢复为新草稿"},
		{"page_publish", "publish_page", "publish", "发布指定的最新 revision"},
		{"withdraw", "unpublish_page", "unpublish", "撤回公开页面"},
		{"delete", "delete_page", "delete", "删除已撤回且已解绑的页面及全部历史版本"},
	} {
		add(s, a, op.scope, op.name, op.desc+"，需当前 version", func(ctx context.Context, p content.PageChange) (any, error) {
			v, e := c.ChangePage(ctx, o, op.action, p, content.PageInput{})
			if e != nil {
				return nil, e
			}
			return toolResult{map[string]any{"id": v.ID, "version": v.Version, "revision": v.Revision}, v}, nil
		})
	}
	add(s, a, "site", "update_site", "按字段更新站点设置，discovery 内可逐项配置 SEO、GEO、GA4，measurement_id 格式 G-XXXXXXXXXX。version 来自 site。省略的字段原样保留，数组整体替换，空数组清空。navigation、footer_links、bottom_links 以 page_id 或 url 绑定，内置页面用 url。导航同名 group 合并为下拉菜单，icon 可选 home/file/folder/tags/archive/info/link/search/user/star/book/rss。页脚 preview=true 展示内容预览", func(ctx context.Context, p sitePatch) (any, error) {
		v, e := c.Site(ctx)
		if e != nil {
			return nil, e
		}
		if p.Version != v.Version {
			return nil, content.ErrConflict
		}
		p.apply(&v)
		if e = c.SaveSite(ctx, o.Actor, o.Org, v); e != nil {
			return nil, e
		}
		return toolResult{map[string]int64{"version": p.Version + 1}, v}, nil
	})
}

type sitePatch struct {
	Discovery          *discoveryPatch       `json:"discovery,omitempty"`
	Version            int64                 `json:"version"`
	FoundedOn          *string               `json:"founded_on,omitempty"`
	RegistrationClosed *bool                 `json:"registration_closed,omitempty"`
	IcpNumber          *string               `json:"icp_number,omitempty"`
	PoliceNumber       *string               `json:"police_number,omitempty"`
	Copyright          *string               `json:"copyright,omitempty"`
	Navigation         *[]content.FooterLink `json:"navigation,omitempty"`
	BottomLinks        *[]content.FooterLink `json:"bottom_links,omitempty"`
	SocialLinks        *[]content.SocialLink `json:"social_links,omitempty"`
	FooterLinks        *[]content.FooterLink `json:"footer_links,omitempty"`
	Avatar             *string               `json:"avatar,omitempty"`
	Nickname           *string               `json:"nickname,omitempty"`
	Bio                *string               `json:"bio,omitempty"`
	Slogan             *string               `json:"slogan,omitempty"`
	Subtitle           *string               `json:"subtitle,omitempty"`
	Announcement       *string               `json:"announcement,omitempty"`
	Github             *string               `json:"github,omitempty"`
	Website            *string               `json:"website,omitempty"`
	Closed             *bool                 `json:"closed,omitempty"`
	Icon               *string               `json:"icon,omitempty"`
	Title              *string               `json:"title,omitempty"`
	Description        *string               `json:"description,omitempty"`
	LogoAssetID        *string               `json:"logo_asset_id,omitempty"`
	BrandColor         *string               `json:"brand_color,omitempty"`
	Theme              *string               `json:"theme,omitempty"`
	SEOTitle           *string               `json:"seo_title,omitempty"`
	SEODescription     *string               `json:"seo_description,omitempty"`
	ShareImageAssetID  *string               `json:"share_image_asset_id,omitempty"`
}

func (p sitePatch) apply(v *content.Site) {
	if d := p.Discovery; d != nil {
		if v.Discovery == nil {
			v.Discovery = &content.Discovery{}
		}
		if d.NoIndex != nil {
			v.Discovery.NoIndex = *d.NoIndex
		}
		if d.TitleTemplate != nil {
			v.Discovery.TitleTemplate = *d.TitleTemplate
		}
		if d.GoogleVerification != nil {
			v.Discovery.GoogleVerification = *d.GoogleVerification
		}
		if d.BingVerification != nil {
			v.Discovery.BingVerification = *d.BingVerification
		}
		if d.BaiduVerification != nil {
			v.Discovery.BaiduVerification = *d.BaiduVerification
		}
		if d.GeoEnabled != nil {
			v.Discovery.GeoEnabled = *d.GeoEnabled
		}
		if d.Entity != nil {
			v.Discovery.Entity = *d.Entity
		}
		if d.Author != nil {
			v.Discovery.Author = *d.Author
		}
		if d.Expertise != nil {
			v.Discovery.Expertise = *d.Expertise
		}
		if d.Introduction != nil {
			v.Discovery.Introduction = *d.Introduction
		}
		if d.SameAs != nil {
			v.Discovery.SameAs = *d.SameAs
		}
		if d.BlockAI != nil {
			v.Discovery.BlockAI = *d.BlockAI
		}
		if d.LLMsEnabled != nil {
			v.Discovery.LLMsEnabled = *d.LLMsEnabled
		}
		if d.GAEnabled != nil {
			v.Discovery.GAEnabled = *d.GAEnabled
		}
		if d.MeasurementID != nil {
			v.Discovery.MeasurementID = *d.MeasurementID
		}
	}
	if p.FoundedOn != nil {
		v.FoundedOn = *p.FoundedOn
	}
	if p.RegistrationClosed != nil {
		v.RegistrationClosed = *p.RegistrationClosed
	}
	if p.IcpNumber != nil {
		v.IcpNumber = *p.IcpNumber
	}
	if p.PoliceNumber != nil {
		v.PoliceNumber = *p.PoliceNumber
	}
	if p.Copyright != nil {
		v.Copyright = *p.Copyright
	}
	if p.BottomLinks != nil {
		v.BottomLinks = *p.BottomLinks
	}
	if p.Navigation != nil {
		v.Navigation = *p.Navigation
	}
	if p.SocialLinks != nil {
		v.SocialLinks = *p.SocialLinks
	}
	if p.FooterLinks != nil {
		v.FooterLinks = *p.FooterLinks
	}
	if p.Avatar != nil {
		v.Avatar = *p.Avatar
	}
	if p.Nickname != nil {
		v.Nickname = *p.Nickname
	}
	if p.Bio != nil {
		v.Bio = *p.Bio
	}
	if p.Slogan != nil {
		v.Slogan = *p.Slogan
	}
	if p.Subtitle != nil {
		v.Subtitle = *p.Subtitle
	}
	if p.Announcement != nil {
		v.Announcement = *p.Announcement
	}
	if p.Github != nil {
		v.Github = *p.Github
	}
	if p.Website != nil {
		v.Website = *p.Website
	}
	if p.Closed != nil {
		v.Closed = *p.Closed
	}
	if p.Icon != nil {
		v.Icon = *p.Icon
	}
	if p.Title != nil {
		v.Title = *p.Title
	}
	if p.Description != nil {
		v.Description = *p.Description
	}
	if p.LogoAssetID != nil {
		v.LogoAssetID = *p.LogoAssetID
	}
	if p.BrandColor != nil {
		v.BrandColor = *p.BrandColor
	}
	if p.Theme != nil {
		v.Theme = *p.Theme
	}
	if p.SEOTitle != nil {
		v.SEOTitle = *p.SEOTitle
	}
	if p.SEODescription != nil {
		v.SEODescription = *p.SEODescription
	}
	if p.ShareImageAssetID != nil {
		v.ShareImageAssetID = *p.ShareImageAssetID
	}
}

type discoveryPatch struct {
	NoIndex            *bool     `json:"no_index,omitempty"`
	TitleTemplate      *string   `json:"title_template,omitempty"`
	GoogleVerification *string   `json:"google_verification,omitempty"`
	BingVerification   *string   `json:"bing_verification,omitempty"`
	BaiduVerification  *string   `json:"baidu_verification,omitempty"`
	GeoEnabled         *bool     `json:"geo_enabled,omitempty"`
	Entity             *string   `json:"entity,omitempty"`
	Author             *string   `json:"author,omitempty"`
	Expertise          *string   `json:"expertise,omitempty"`
	Introduction       *string   `json:"introduction,omitempty"`
	SameAs             *[]string `json:"same_as,omitempty"`
	BlockAI            *bool     `json:"block_ai,omitempty"`
	LLMsEnabled        *bool     `json:"llms_enabled,omitempty"`
	GAEnabled          *bool     `json:"ga_enabled,omitempty"`
	MeasurementID      *string   `json:"measurement_id,omitempty"`
}
