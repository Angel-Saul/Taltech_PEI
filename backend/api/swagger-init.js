// Arranca Swagger UI. Está en un archivo aparte (y no dentro de swagger.html) para que la
// Content-Security-Policy de /docs no tenga que permitir scripts en línea.
window.addEventListener('load', function () {
  window.ui = SwaggerUIBundle({ url: '/openapi.yaml', dom_id: '#swagger-ui' });
});
