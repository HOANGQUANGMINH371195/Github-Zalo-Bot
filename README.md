# GitHub to Zalo Bot

Bot nhận sự kiện GitHub và gửi thông báo vào nhóm Zalo. Phần dịch vụ được viết bằng Go, còn mọi tương tác với Zalo được cô lập trong một adapter Node.js dùng `zca-js`.

Dự án hướng tới người không chuyên lập trình: có thể triển khai trên Render Free, đăng nhập bằng QR, chọn nhóm và tạo cấu hình ngay trên giao diện web; không cần clone source, database hoặc uptime monitor.

## Cách bot chạy

Bot không cần chạy liên tục 24/7 và không polling GitHub:

1. Khi repository có push, pull request hoặc sự kiện đã chọn, GitHub Actions khởi chạy.
2. Action gọi endpoint của bot và tự thử lại trong lúc Render Free thức dậy.
3. Render khởi động tiến trình, đọc `BOT_CONFIG_BUNDLE` và khôi phục **cùng phiên Zalo đã lưu** bằng cookie, IMEI và user-agent cũ. Bot không tạo QR, thiết bị hoặc tài khoản mới ở mỗi event.
4. Bot xác minh chữ ký, gửi thông báo rồi không tạo thêm traffic. Render tự sleep lại sau thời gian idle của gói Free.

Nếu nhiều event đến trong cùng thời gian Render còn thức, phiên đang kết nối được dùng lại. Chỉ khi Render đã sleep/restart thì tiến trình mới phải khôi phục phiên một lần nữa.

## Giới hạn cần biết

Đây là giải pháp dùng API Zalo cá nhân không chính thức. Vì vậy không ai có thể bảo đảm tài khoản sẽ không bị cảnh báo, thu hồi phiên hoặc khóa. Việc quét QR/tạo phiên mới liên tục có rủi ro cao hơn; dự án này không làm như vậy mà tái sử dụng cùng phiên đã lưu. Tuy nhiên mỗi lần Render khởi động lại vẫn cần xác thực phiên cookie với Zalo. Nên dùng tài khoản phụ dành riêng cho bot, giữ nguyên vùng deploy, không đăng nhập/đăng xuất bất thường và không gửi thông báo với tần suất quá cao.

Render Free sẽ sleep sau 15 phút không có request và có thể mất khoảng một phút để thức lại. GitHub webhook trực tiếp chỉ chờ khoảng 10 giây và không tự redeliver khi thất bại. Vì vậy cấu hình khuyến nghị dùng GitHub Action đi kèm để retry lúc cold start, thay vì uptime monitor hoặc webhook trực tiếp.

GitHub Actions dùng standard runner là miễn phí cho repository public. Repository private dùng hạn mức phút miễn phí của tài khoản; repository có tần suất event rất lớn có thể hết hạn mức. Render và GitHub có thể thay đổi chính sách Free trong tương lai. Tham khảo [giới hạn Render Free](https://render.com/docs/free), [GitHub Actions billing](https://docs.github.com/en/actions/concepts/billing-and-usage) và [cách GitHub xử lý webhook thất bại](https://docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries).

Render Free cũng dùng filesystem tạm, vì vậy dự án không lưu phiên vào file. Phiên Zalo và cấu hình được mã hóa thành `BOT_CONFIG_BUNDLE`, sau đó lưu dưới dạng biến môi trường Render để còn nguyên qua sleep, restart và deploy lại.

Từ bản dùng khóa mã hóa riêng, bundle có tiền tố `gzb2`. Bundle `gzb1` cũ không được tự động giải mã bằng `SETUP_PASSWORD` nữa để tránh dùng password hash yếu; người nâng cấp từ bản cũ cần quét QR và tạo bundle mới một lần.

Cơ chế này không làm cookie Zalo tồn tại vĩnh viễn. Cookie vẫn có thể hết hạn hoặc bị thu hồi khi:

- Đăng xuất tài khoản hoặc đổi mật khẩu.
- Phiên không hoạt động lâu.
- Zalo phát hiện hoạt động bất thường.
- Zalo thay đổi cơ chế đăng nhập hoặc giao thức web.

Khi đó cần quét QR lại và thay `BOT_CONFIG_BUNDLE`. Không có hệ thống dùng cookie cá nhân nào có thể bảo đảm chạy vĩnh viễn.

## Triển khai trên Render Free

[Mở trang Deploy to Render](https://render.com/deploy?repo=https://github.com/HOANGQUANGMINH371195/Github-Zalo-Bot)

1. Đăng nhập Render và tạo Blueprint từ liên kết trên.
2. Khi Render hỏi `SETUP_PASSWORD`, nhập mật khẩu riêng có ít nhất 12 ký tự. Hãy lưu mật khẩu này để mở trang setup. Render tự sinh `BUNDLE_ENCRYPTION_KEY` riêng để mã hóa cấu hình.
3. Chờ deploy xong và mở URL của service.
4. Trang setup hiện form đăng nhập. Chỉ nhập `SETUP_PASSWORD`; không có username.
5. Chọn **Tạo mã QR**, quét bằng tài khoản Zalo dành cho bot và xác nhận trên điện thoại.
6. Chọn nhóm Zalo trên giao diện. Bot tự nhận repository từ payload đã ký, đồng thời theo dõi mọi nhánh và mọi event được workflow hỗ trợ.
7. Chọn **Tạo cấu hình** rồi sao chép giá trị được tạo.
8. Trong Render mở **Environment**, thêm `BOT_CONFIG_BUNDLE`, dán giá trị, sau đó chọn **Save and deploy**.
9. Trong repository cần theo dõi, tạo Actions secret và file workflow đúng theo nội dung giao diện sinh sẵn. Có thể tạo cả hai trực tiếp trên website GitHub.

Sau bước 9, event GitHub mới sẽ đánh thức bot khi cần. Không có uptime monitor, cron hoặc kết nối chạy nền. Push vào chính repository `Github-Zalo-Bot` mới kích hoạt auto-deploy của Render; push vào repository được theo dõi chỉ kích hoạt workflow thông báo.

## Cấu hình GitHub Actions

Trong repository cần theo dõi:

1. Mở **Settings**, **Secrets and variables**, **Actions**, tạo repository secret tên `ZALO_BOT_WEBHOOK_SECRET` bằng secret do giao diện bot sinh ra.
2. Mở tab **Actions** hoặc **Code**, tạo `.github/workflows/zalo-notify.yml` và dán workflow do giao diện bot sinh ra.
3. Commit file. Từ event tiếp theo, Action sẽ đánh thức Render và retry tối đa khoảng vài phút.

Workflow được sinh tự động với tất cả event repository mà GitHub Actions hỗ trợ và không có bộ lọc branch. GitHub Actions không cung cấp wildcard cho tên event nên danh sách trigger được ghi rõ trong YAML. Trigger `workflow_run` mặc định theo dõi workflow tên `CI`; sửa `workflows: ["CI"]` nếu workflow nguồn dùng tên khác. Giới hạn này tránh workflow thông báo tự kích hoạt lại chính nó. Với pull request từ fork, GitHub không cấp repository secret cho workflow không tin cậy nên thông báo có thể bị bỏ qua.

Workflow relay là mã Node độc lập nằm ngay trong file YAML, không gọi external action. Vì vậy policy của organization chặn action bên ngoài không ảnh hưởng đến bot.

Bot có định dạng chi tiết cho:

- `push`, gồm tạo/xóa branch được thể hiện trong push payload.
- `pull_request`, `pull_request_review`, `pull_request_review_comment`.
- `workflow_run`, `workflow_job`.
- `create`, `delete`.
- `issues`, `issue_comment`.
- `release`.

Mọi GitHub event khác vẫn được hỗ trợ bằng định dạng tổng quát gồm tên event, action, người thực hiện, repository và liên kết. Vì payload của GitHub rất đa dạng, định dạng tổng quát không thể cung cấp đầy đủ chi tiết riêng của từng loại event.

Workflow ký payload bằng HMAC-SHA256. Server giới hạn payload 2 MiB, tự đọc repository từ payload, chống delivery trùng trong bộ nhớ và gửi lại tối đa ba lần khi Zalo lỗi tạm thời. Secret chỉ nằm trong GitHub Actions secret, không được ghi vào workflow hay log. Chỉ đặt secret này trong repository mà bạn muốn cho phép gửi thông báo.

## Khi phiên Zalo hết hạn

1. Mở URL Render của bot và đăng nhập bằng `SETUP_PASSWORD`.
2. Chọn **Tạo mã QR** và đăng nhập lại. Ngay khi tạo QR mới, giao diện xóa danh sách nhóm cũ; sau khi xác nhận, nó chỉ tải nhóm của tài khoản vừa đăng nhập.
3. Tạo cấu hình mới. Webhook secret cũ được giữ lại nếu service vẫn đọc được bundle cũ.
4. Thay giá trị `BOT_CONFIG_BUNDLE` trong Render và deploy lại.

Đổi `SETUP_PASSWORD` không làm mất bundle vì khóa mã hóa đã được tách riêng. Nếu `BUNDLE_ENCRYPTION_KEY` bị đổi hoặc mất, bundle cũ không thể giải mã; khi đó cần xóa `BOT_CONFIG_BUNDLE`, deploy, đăng nhập QR và setup lại từ đầu.

## Kiến trúc DDD

```text
cmd/server                         composition entry point
internal/domain                    model và port thuần nghiệp vụ
internal/application               setup và xử lý notification
internal/infrastructure/bundle     adapter mã hóa cấu hình
internal/infrastructure/github     adapter định dạng GitHub event
internal/infrastructure/zalo       Go adapter gọi bridge nội bộ
internal/interface/httpui          HTTP webhook, API và setup UI
internal/initialize                wiring và lifecycle
bridge                             anti-corruption layer dùng zca-js
```

Dependency đi từ interface/infrastructure vào application/domain. `domain` không import `zca-js`, HTTP hay chi tiết mã hóa. Vì vậy khi Zalo thay đổi, phần cần sửa chủ yếu nằm trong `bridge/server.mjs`; business rule và webhook không bị ảnh hưởng.

## Chạy local

Yêu cầu Go 1.22 trở lên và Node.js 20 trở lên.

```bash
cd bridge
npm ci
cd ..
export SETUP_PASSWORD='a-local-password-at-least-12-chars'
export BUNDLE_ENCRYPTION_KEY='a-local-random-key-at-least-32-characters'
go run ./cmd/server
```

Mở `http://localhost:10000`. Tiến trình Go tự khởi động và quản lý bridge Node.js.

Kiểm tra toàn bộ:

```bash
make check
docker build -t github-zalo-bot .
```

## Nâng cấp zca-js

Phiên bản được khóa trong `bridge/package.json` và `bridge/package-lock.json` để build có thể tái lập. Dependabot kiểm tra hằng tuần và tạo pull request khi có bản mới.

Nâng cấp thủ công:

```bash
cd bridge
npm install zca-js@latest --save-exact
npm run check
cd ..
go test ./...
docker build -t github-zalo-bot .
```

Nếu API mới không tương thích, chỉ điều chỉnh `bridge/server.mjs` theo API mới rồi chạy lại CI. Không đưa code giải mã giao thức Zalo vào domain hoặc application.

## CI/CD

- CI chạy Go race tests, vet, build, Node syntax check, npm audit và Docker build.
- CodeQL quét Go và JavaScript trên pull request, main và lịch hằng tuần.
- Dependabot theo dõi npm, Go modules, Docker image và GitHub Actions.
- Render tự deploy mỗi commit vào `main`.
- Tag dạng `v*` tạo container release trên GitHub Container Registry.

## Cảm ơn

Dự án này sẽ không thể hình thành nếu thiếu công sức của các dự án cộng đồng sau:

- Chân thành cảm ơn [RFS-ADRENO/zca-js](https://github.com/RFS-ADRENO/zca-js) đã duy trì phần triển khai Zalo mới và thường xuyên cập nhật. Dự án này dùng `zca-js` trực tiếp qua adapter Node.js.
- Chân thành cảm ơn [tranhaonguyendev/Za-go](https://github.com/tranhaonguyendev/Za-go) đã cung cấp bản triển khai Go và nhiều tham chiếu có giá trị về model, request flow và cách tổ chức mã nguồn Zalo.

## License

MIT. Xem [LICENSE](LICENSE).
