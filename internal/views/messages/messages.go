// Package messages holds the bot's chat messages as templates.
//
// The .html files are Telegram HTML (parse mode HTML), rendered with html/template, so values
// such as event titles and names are escaped automatically. The .txt files are plain text,
// rendered with text/template. Leading and trailing whitespace of a rendered message is removed.
package messages

import "embed"

// Files are the message templates.
//
//go:embed *.html *.txt
var Files embed.FS
