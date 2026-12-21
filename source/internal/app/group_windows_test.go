package app

import "os"

func testGroupID() int { return os.Getpid() }
