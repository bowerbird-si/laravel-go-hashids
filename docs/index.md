# laravel-go-hashids

Turn ids into short strings such as `jR` and back, with the same hashes as PHP's hashids, in Go and in Laravel for Go. A Go port of [vinkla/hashids](https://github.com/vinkla/laravel-hashids).

A hash hides a number from a casual reader. It is not encryption and not a permission check: decode it,
then look the record up and authorise the request as with any other id.

Install the pre-release from the main branch.

| If you want to… | Read |
| --- | --- |
| Install the package, encode and decode ids, handle errors | [Getting started](getting-started.md) |
| Use several salts or settings in one program | [Connections](connections.md) |
| Configure it in a Laravel for Go app and decode route parameters | [Laravel for Go](laravel.md) |
| Find the Go equivalent of a PHP call | [Migrating from PHP](migrating-from-php.md) |
| Know what a hash protects and what it doesn't | [Security](security.md) |

Community package, not affiliated with Laravel.
