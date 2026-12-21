package hey

import "context"

// RequestOptions change how one call is sent, without a client of its own for it. Attach
// them to the call's context with WithRequestOptions:
//
//	ctx = hey.WithRequestOptions(ctx, hey.RequestOptions{NoCache: true})
//	boxes, err := client.Boxes().List(ctx)
//
// They reach every request the call makes — each attempt, the resend after a refreshed
// 401, and each page a list walks — through a modelled operation or a raw helper alike,
// and nothing past the call: the next call made without them is sent as the client is
// configured. The zero value changes nothing.
//
// Each option can only take something away from how the client would send the call, never
// add to it: no option makes the SDK resend a request it would not have resent, or answer
// from a cache it would not have consulted.
type RequestOptions struct {
	// NoCache keeps the call's reads away from the client's response cache: nothing is
	// looked up, no If-None-Match is sent from it, and nothing the call reads is stored.
	// For a read whose ETag covers less than the body it answers, which a 304 must not
	// answer from what the cache holds. A client without a cache is unchanged by it.
	NoCache bool

	// NoRetry sends each request of the call once on a failure the client would
	// otherwise resend: a retryable status (429, 503 and the like) or no answer at all. A
	// 401 that a credential refresh answered is still sent once more, since HEY did not act
	// on it. For a write that must not go out twice even where its operation's policy would
	// resend it.
	NoRetry bool

	// Freshness is how the call uses the client's read-your-writes tokens
	// (docs/write-consistency.md "Freshness mode"): FreshnessAutomatic, the zero value,
	// attaches them to every GET and HEAD; FreshnessRequire also fails a read HEY does not
	// confirm fresh, with a *NotConfirmedError; FreshnessOmit attaches none. Ignored on a
	// write but for FreshnessOmit, which a write never needs.
	Freshness FreshnessMode

	// IdempotencyKey is the key a create sends as its Idempotency-Key, exactly as given on
	// every attempt, in place of the one the SDK would mint: for an app that persists a
	// queued write's key with it. It applies to the POST of a modelled operation that is
	// neither idempotent nor unsigned, and is ignored on any other request. A key empty
	// (no key), over 257 characters or holding a character outside 0x20-0x7E is refused
	// with a usage error before anything is sent.
	IdempotencyKey string
}

type requestOptionsKey struct{}

// WithRequestOptions returns a copy of ctx carrying opts for the calls made with it, added
// to any options ctx already carries: an option set on an outer context stays set, so a
// helper that adds NoRetry does not undo its caller's NoCache. A Freshness or an
// IdempotencyKey opts sets replaces the outer one; left unset, the outer one stays.
func WithRequestOptions(ctx context.Context, opts RequestOptions) context.Context {
	outer := requestOptionsOf(ctx)
	merged := RequestOptions{
		NoCache:        outer.NoCache || opts.NoCache,
		NoRetry:        outer.NoRetry || opts.NoRetry,
		Freshness:      outer.Freshness,
		IdempotencyKey: outer.IdempotencyKey,
	}
	if opts.Freshness != "" {
		merged.Freshness = opts.Freshness
	}
	if opts.IdempotencyKey != "" {
		merged.IdempotencyKey = opts.IdempotencyKey
	}
	return context.WithValue(ctx, requestOptionsKey{}, merged)
}

// RequestOptionsFromContext returns the options WithRequestOptions attached to ctx, and
// whether there were any.
func RequestOptionsFromContext(ctx context.Context) (RequestOptions, bool) {
	opts, ok := ctx.Value(requestOptionsKey{}).(RequestOptions)
	return opts, ok
}

// requestOptionsOf is the options the call made with ctx carries, or none.
func requestOptionsOf(ctx context.Context) RequestOptions {
	opts, _ := RequestOptionsFromContext(ctx)
	return opts
}

// refreshedAuth reports whether err is the 401 a credential refresh answered, which
// singleRequest reports as a retryable authentication error so its caller sends it again.
func refreshedAuth(err *Error) bool {
	return err.Code == CodeAuth && err.Retryable
}
