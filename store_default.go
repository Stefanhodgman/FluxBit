//go:build !store

package main

// isStoreBuild indicates this is NOT a Microsoft Store build
// Non-store builds can offer Npcap download functionality
const isStoreBuild = false
