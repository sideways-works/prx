package prx

// PageCode is why a host refused a page's event or ended a page, the same
// over every transport. A client reads a code it doesn't know as
// [CodeFailed].
type PageCode string

// The page codes.
const (
	// CodeSignedOut is a viewer who isn't signed in, or no longer is.
	CodeSignedOut PageCode = "signed_out"
	// CodeForbidden is a viewer who lacks the access the page or the
	// action needs, or an interceptor's refusal.
	CodeForbidden PageCode = "forbidden"
	// CodeGone is a page, plugin or pin no longer there.
	CodeGone PageCode = "gone"
	// CodeInvalid is what the page sent the host couldn't read, or an
	// event whose element or action isn't on the page.
	CodeInvalid PageCode = "invalid"
	// CodeFailed is anything else: the plugin or the host failed, a tree
	// the host's checks refused among them.
	CodeFailed PageCode = "failed"
)

// PageCodes are every page code.
var PageCodes = []PageCode{CodeSignedOut, CodeForbidden, CodeGone, CodeInvalid, CodeFailed} //nolint:gochecknoglobals // a list to read

// MaxTreeBytes bounds a tree a host keeps, as JSON: a host refuses an
// answer whose tree is larger.
const MaxTreeBytes = 1 << 20
