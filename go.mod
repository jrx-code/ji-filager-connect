module github.com/jrx-code/ji-filager-connect

go 1.26.11

require github.com/prusa3d/prusa-connect/sdk v0.0.0

// The sdk is built from the checkout this module was written beside, so a
// change there is seen here without a release.
replace github.com/prusa3d/prusa-connect/sdk => ./.core/sdk
