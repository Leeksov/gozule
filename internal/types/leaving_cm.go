package types

import "fmt"

type LeavingCM struct{}

func NewLeavingCM() *LeavingCM {
	return &LeavingCM{}
}

func (l *LeavingCM) Close() {
	fmt.Println("[*] deleting temporary directory..")
}
