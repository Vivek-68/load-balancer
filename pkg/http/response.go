package http

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Response struct {
	Protocol   string
	StatusCode int
	StatusText string
	Headers    map[string][]string
	Body       []byte
}

func NewResponse() *Response {
	return &Response{
		Protocol: "HTTP/1.1",
		Headers: make(map[string][]string),
	}
}

func WriteResponse(writer io.Writer, resp *Response) error {
	fmt.Fprintf(writer, "%s %d %s\r\n",resp.Protocol, resp.StatusCode, resp.StatusText)
	contentLength := len(resp.Body)
	resp.Headers["content-length"] = []string{strconv.Itoa(contentLength)}

	for key, value := range resp.Headers {
		for _, v := range value {
			fmt.Fprintf(writer, "%s: %s\r\n", key, v)
		}
	}
	fmt.Fprintf(writer, "\r\n")
	writer.Write(resp.Body)

	return nil
}

func ParseResponse(reader *bufio.Reader) (*Response,error){
	response := NewResponse()
	line,err := reader.ReadString('\n')
	if err != nil{
		return nil,err
	}
	line = strings.TrimRight(line,"\r\n")
	reqFields := strings.SplitN(line," ",3)
	if len(reqFields) != 3{
		return nil, fmt.Errorf("malformed response line")
	}
	response.Protocol = reqFields[0]
	response.StatusCode,err = strconv.Atoi(reqFields[1])
	if err != nil{
		return nil,err
	}
	response.StatusText = reqFields[2]
	for{
		line,err = reader.ReadString('\n')
		if err != nil{
			return nil,err
		}
		line = strings.TrimRight(line,"\r\n")
		if line == ""{
			break
		}
		headerField := strings.SplitN(line,":",2)
		if len(headerField) != 2{
			return nil, fmt.Errorf("malformed response header")
		}
		headerKey := strings.ToLower(headerField[0])
		headerValue := strings.TrimSpace(headerField[1])
		currHeaderValues := response.Headers[headerKey]
		currHeaderValues = append(currHeaderValues, headerValue)
		response.Headers[headerKey] = currHeaderValues
	}
	contentLengthSlice,ok := response.Headers["content-length"]
	if !ok{
		return response,nil
	}
	if len(contentLengthSlice) > 1 {
		return nil, fmt.Errorf("malformed content-length header")
	}
	contentLength,err := strconv.Atoi(contentLengthSlice[0])
	if err != nil{
		return nil,err
	}
	buffer := make([]byte,contentLength)
	_,err = io.ReadFull(reader,buffer)
	if err != nil{
		return nil,err
	}
	response.Body = buffer
	return response,nil

}
