//go:build store

package main

// isStoreBuild indicates this is a Microsoft Store build
// Store builds disable Npcap download functionality since
// the Store sandboxing prevents driver installation anyway
const isStoreBuild = true
