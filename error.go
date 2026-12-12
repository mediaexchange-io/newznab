package newznab

import "fmt"

// Newznab API error codes.
//
// The API documentation's error table lists 300 for both "No such item" and
// "Item already exists", but the function reference uses 310 for "Item
// already exists" (cartadd); ErrCodeItemExists follows the function
// reference. ErrCodeRequestLimit and ErrCodeDownloadLimit come from the nZEDb
// API specification.
const (
	ErrCodeIncorrectCredentials   = 100 // Incorrect user credentials
	ErrCodeAccountSuspended       = 101 // Account suspended
	ErrCodeInsufficientPrivileges = 102 // Insufficient privileges/not authorized
	ErrCodeRegistrationDenied     = 103 // Registration denied
	ErrCodeRegistrationsClosed    = 104 // Registrations are closed
	ErrCodeEmailTaken             = 105 // Invalid registration (email address taken)
	ErrCodeEmailBadFormat         = 106 // Invalid registration (email bad format)
	ErrCodeRegistrationFailed     = 107 // Registration failed (data error)
	ErrCodeMissingParameter       = 200 // Missing parameter
	ErrCodeIncorrectParameter     = 201 // Incorrect parameter
	ErrCodeNoSuchFunction         = 202 // No such function
	ErrCodeFunctionNotAvailable   = 203 // Function not available
	ErrCodeNoSuchItem             = 300 // No such item
	ErrCodeItemExists             = 310 // Item already exists
	ErrCodeRequestLimit           = 500 // Request limit reached
	ErrCodeDownloadLimit          = 501 // Download limit reached
	ErrCodeUnknown                = 900 // Unknown error
	ErrCodeAPIDisabled            = 910 // API disabled
)

// Error is a Newznab API error response:
//
//	<error code="100" description="Incorrect user credentials"/>
//
// Newznab returns errors with an HTTP 200 status, so they are detected by
// the document's root element. Decode returns them as *Error. Some indexers
// and proxies send them with a 4xx or 5xx status instead; the Client's
// search functions and Get return those as *Error too.
type Error struct {
	Code        int    `xml:"code,attr"`
	Description string `xml:"description,attr"`
}

// Error implements the error interface.
func (e *Error) Error() string {
	return fmt.Sprintf("newznab: error %d: %s", e.Code, e.Description)
}
