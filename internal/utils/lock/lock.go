package lock

import (
	"bufio"
	"context"
	"fmt"
	"os"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func ReadLockFile(_ context.Context) ([]string, error) {
	file, err := os.Open(datastruct.LockFile)
	if err != nil {
		return nil, fmt.Errorf("couldn't open lockfile: %w", err)
	}
	defer file.Close()

	var lines []string

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading lockfile: %w", err)
	}

	return lines, nil
}
