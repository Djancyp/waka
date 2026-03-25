package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

var (
	logFile  *os.File
	debug    = false
	logPath  string
)

// Init initializes the logger
func Init(enabled bool, customPath string) error {
	debug = enabled
	
	if !debug {
		return nil
	}
	
	// Determine log path
	if customPath != "" {
		logPath = customPath
	} else {
		// Default to current directory
		cwd, err := os.Getwd()
		if err != nil {
			cwd = "."
		}
		logPath = filepath.Join(cwd, "waka.log")
	}
	
	// Create log file
	var err error
	logFile, err = os.Create(logPath)
	if err != nil {
		return fmt.Errorf("failed to create log file: %w", err)
	}
	
	// Write header
	writeLog("=== WAKA DEBUG LOG ===")
	writeLog("Started: %s", time.Now().Format(time.RFC3339))
	writeLog("Go Version: %s", runtime.Version())
	writeLog("OS/Arch: %s/%s", runtime.GOOS, runtime.GOARCH)
	writeLog("======================")
	
	return nil
}

// Close closes the log file
func Close() {
	if logFile != nil {
		writeLog("=== LOG END ===")
		logFile.Close()
		logFile = nil
	}
}

// Debug logs a debug message
func Debug(format string, args ...interface{}) {
	if !debug {
		return
	}
	writeLog("DEBUG: "+format, args...)
}

// Info logs an info message
func Info(format string, args ...interface{}) {
	if !debug {
		return
	}
	writeLog("INFO: "+format, args...)
}

// Error logs an error message
func Error(format string, args ...interface{}) {
	if !debug {
		return
	}
	writeLog("ERROR: "+format, args...)
}

// Stream logs a streaming event
func Stream(format string, args ...interface{}) {
	if !debug {
		return
	}
	writeLog("STREAM: "+format, args...)
}

// writeLog writes a log entry
func writeLog(format string, args ...interface{}) {
	timestamp := time.Now().Format("2006-01-02 15:04:05.000")
	message := fmt.Sprintf(format, args...)
	
	// Get caller info
	_, file, line, ok := runtime.Caller(2)
	if ok {
		file = filepath.Base(file)
	} else {
		file = "unknown"
		line = 0
	}
	
	logEntry := fmt.Sprintf("[%s] %s:%d %s\n", timestamp, file, line, message)
	
	// Write to file
	if logFile != nil {
		logFile.WriteString(logEntry)
		logFile.Sync()
	}
	
	// Also print to stderr for visibility during development
	fmt.Fprintf(os.Stderr, "%s", logEntry)
}

// GetLogPath returns the current log file path
func GetLogPath() string {
	return logPath
}

// IsDebug returns true if debug logging is enabled
func IsDebug() bool {
	return debug
}
