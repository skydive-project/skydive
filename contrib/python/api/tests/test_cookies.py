import unittest
from email.message import Message
from io import BytesIO

try:
    from urllib.response import addinfourl
except ImportError:
    from urllib import addinfourl

from skydive.auth import request
from skydive.rest.client import RESTClient


class LoginCookieTest(unittest.TestCase):
    def check_cookies(self, scheme):
        sent = {}

        def respond(handler, connection, req, **kwargs):
            url = req.get_full_url()
            sent[url] = req.get_header("Cookie")
            headers = Message()
            headers.getheaders = headers.get_all  # Python 2 cookielib
            headers["Content-Type"] = "application/json"
            if url.endswith("/login"):
                headers["Set-Cookie"] = "authtoken=test-token; Path=/"
            response = addinfourl(BytesIO(b"{}"), headers, url, 200)
            response.msg = "OK"
            return response

        handler = request.AbstractHTTPHandler
        self.addCleanup(setattr, handler, "do_open", handler.do_open)
        handler.do_open = respond
        client = RESTClient(
            "example.invalid",
            scheme=scheme,
            username="user",
            password="dummy",
            cookies={"tenant": "sample"},
        )
        client.request("/api/status")

        base = scheme + "://example.invalid"
        self.assertEqual(sent[base + "/login"], "tenant=sample")
        self.assertEqual(
            sorted(sent[base + "/api/status"].split("; ")),
            ["authtoken=test-token", "tenant=sample"],
        )

    def test_http_cookies(self):
        self.check_cookies("http")

    def test_https_cookies(self):
        self.check_cookies("https")
