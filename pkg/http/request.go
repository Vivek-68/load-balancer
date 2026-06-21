package http

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Request struct {
	Method   string
	Path     string
	Protocol string
	Headers  map[string][]string
	Body     []byte
}

func NewRequest() *Request {
	return &Request{
		Protocol: "HTTP/1.1",
		Headers: make(map[string][]string),
	}
}

func ParseRequest(reader *bufio.Reader) (*Request, error) {
	req := NewRequest()
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	reqFields := strings.SplitN(line, " ", 3)
	if len(reqFields) != 3 {
		return nil, fmt.Errorf("malformed request line: %s", line)
	}
	req.Method = reqFields[0]
	req.Path = reqFields[1]
	req.Protocol = reqFields[2]
	for {
		line, err = reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		header := strings.SplitN(line, ":", 2)
		if len(header) != 2 {
			return nil, fmt.Errorf("malformed request header: %s", line)
		}
		key := strings.ToLower(header[0])
		headerValue := strings.TrimSpace(header[1])
		req.Headers[key] = append(req.Headers[key], headerValue)
	}
	contentLength, ok := req.Headers["content-length"]
	if !ok {
		return req, nil
	}
	if len(contentLength) != 1 {
		return nil, fmt.Errorf("malformed content length header: %v", contentLength)
	}
	bodySize, err := strconv.Atoi(contentLength[0])
	if err != nil {
		return nil, fmt.Errorf("invalid content-length value: %s", contentLength[0])
	}
	if bodySize < 0 {
		return nil, fmt.Errorf("malformed content length header value: %d", bodySize)
	}
	buffer := make([]byte, bodySize)
	_, err = io.ReadFull(reader, buffer)
	if err != nil {
		return nil, fmt.Errorf("error while parsing request body %w", err)
	}
	req.Body = buffer
	return req, nil

}

func SerializeRequest(request *Request, writer io.Writer) error {
	method := request.Method
	path := request.Path
	protocol := request.Protocol
	_, err := fmt.Fprintf(writer, "%s %s %s\r\n", method, path, protocol)
	if err != nil {
		return err
	}
	request.Headers["content-length"] = []string{strconv.Itoa(len(request.Body))}
	headers := request.Headers
	for k, v := range headers {
		for _, val := range v {
			fmt.Fprintf(writer, "%s: %s\r\n", k, val)
		}
	}
	_, err = fmt.Fprintf(writer, "\r\n")
	if err != nil {
		return err
	}

	body := request.Body
	for len(body) > 0 {
		n, err := writer.Write(body)
		if err != nil {
			return err
		}
		body = body[n:]
	}
	return nil

}
