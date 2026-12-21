package app

import "syscall"

func testGroupID() int { return syscall.Getpgrp() }
