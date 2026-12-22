module github.com/douglarek/melo

go 1.27.3

tool github.com/egoist/mygo/cmd/mygo

require (
	github.com/egoist/mygo v1.0.0-beta.14.0.20261222010430-867e1cbef715
	github.com/tphakala/go-aac v0.7.2
	github.com/tphakala/go-m4a v0.9.0
	github.com/tphakala/go-mp3 v0.5.0
	golang.org/x/image v0.48.0
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/tphakala/simd v1.16.0 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

// Temporary: egoist/mygo#4264 fixes backgroundaudio's notification click.
// Switch back to upstream main once the fix merges.
replace github.com/egoist/mygo => github.com/douglarek/mygo v0.0.0-20261222015022-9ca15ebd916c
