package router

// bodyLimits lists the routes that accept more than middleware.DefaultBodyLimit.
// A new route that takes a file needs an entry here, or its uploads end in 413.
//
// The first four repeat the limit in their handler (maxUploadBytes,
// uploadMaxBytes, maxPackageSize plus 1 MiB of framing, maxRequestBodyBytes), so
// change both together.
var bodyLimits = map[string]int64{
	"POST /api/download/file":              8 << 30,
	"POST /api/storage/media/files/upload": 8 << 30,
	"POST /api/application/update/offline": 1<<30 + 1<<20,
	"POST /api/mcp":                        1 << 20,
	"POST /api/vm/script/upload":           11 << 20,
	// The script travels as a JSON string, which escaping can make several
	// times longer.
	"POST /api/vm/autostart/:name": 4 << 20,
}
