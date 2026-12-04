// Package hashids encodes non-negative integers as short, reversible hashes, like PHP's
// hashids/hashids, and groups them into named connections like vinkla/hashids.
//
// Hashids is obfuscation, not encryption: a few hashes are enough to recover the shuffled
// alphabet, so a hash is never a secret, a signature or a permission check.
//
// Upstream: https://github.com/vinkla/laravel-hashids (vinkla/hashids 14.0.0) and
// https://github.com/vinkla/hashids (hashids/hashids 5.0.2).
package hashids
