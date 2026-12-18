-- Migration đầu của Agent Management.
--
-- Chỉ đánh dấu điểm bắt đầu đánh số phiên bản schema. Bảng nghiệp vụ (token
-- đăng ký, agent, chứng chỉ) thêm ở migration sau, theo LLD 06.11
-- (ticket 05 của Phase 0).

-- +goose Up
SELECT 1;

-- +goose Down
SELECT 1;
