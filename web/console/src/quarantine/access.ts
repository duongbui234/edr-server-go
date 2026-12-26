import { useCanSendCommands } from "../commands/access";

// Chỉ Administrator và SOC Analyst khôi phục tệp và gỡ ngoại lệ (quarantine.write, LLD 9.4 mục 9), cùng hai vai trò với ra
// lệnh. Trang ẩn nút cho Read-only; nơi chặn thật là server.
export const useCanManageQuarantine = useCanSendCommands;
