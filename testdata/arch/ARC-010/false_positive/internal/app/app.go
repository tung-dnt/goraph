package app

import (
	echo "net/http"

	_ "example.com/fx/internal/echo"
)

var _ = echo.StatusOK
