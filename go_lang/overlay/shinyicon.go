// shinyicon.go 闪光标记绘制。
package main

import "strings"

// shinyIconSize 闪光图标边长(文本绘制按字宽)。
func shinyIconSize() int { return 18 }

// shinyIcon 闪光标记字符(异色精灵前置)。
func shinyIcon() string { return "★" }

// drawShinyIcon 在行首拼闪光标记。
func drawShinyIcon(line string, shiny bool) string {
	if !shiny {
		return line
	}
	return shinyIcon() + " " + strings.TrimSpace(line)
}
