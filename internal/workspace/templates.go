package workspace

// TemplateOpenAPI is the document of a new, blank OpenAPI server.
const TemplateOpenAPI = `openapi: 3.1.0
info:
  title: My API
  version: 1.0.0
paths:
  /hello:
    get:
      summary: Say hello
      parameters:
        - name: name
          in: query
          schema: {type: string}
      responses:
        "200":
          description: A greeting
          content:
            application/json:
              schema:
                type: object
                required: [message]
                properties:
                  message: {type: string}
              example:
                message: Hello, world
`

// TemplatePostman is the collection of a new, blank Postman server.
const TemplatePostman = `{
	"info": {
		"name": "My collection",
		"schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"
	},
	"item": [
		{
			"name": "Get user",
			"request": {"method": "GET", "url": "{{baseUrl}}/users/{{userId}}"},
			"response": [
				{
					"name": "Found",
					"code": 200,
					"header": [{"key": "Content-Type", "value": "application/json"}],
					"body": "{\n  \"id\": \"{{userId}}\",\n  \"name\": \"{{$randomFullName}}\"\n}"
				},
				{
					"name": "Not found",
					"code": 404,
					"header": [{"key": "Content-Type", "value": "application/json"}],
					"body": "{\"error\": \"not found\"}"
				}
			]
		}
	],
	"variable": [{"key": "baseUrl", "value": ""}]
}
`
