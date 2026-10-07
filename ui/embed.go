// Package ui embeds browser assets and server-rendered blog templates.
// Package ui 内嵌浏览器资源与服务端渲染的博客模板。
package ui

import "embed"

// Files contains only shipped UI assets, never runtime uploads.
// Files 只包含随应用交付的界面资源，不包含运行时上传文件。
//
//go:embed static/* templates/*
var Files embed.FS
