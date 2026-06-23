package main

// Pin golang.org/x/sync as a direct module dependency for errgroup (US2 composite fetch).
import _ "golang.org/x/sync/errgroup"
