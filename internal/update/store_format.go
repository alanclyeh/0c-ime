package update

// UserStoreFormat 是本版支援的 user.json 格式版本。指令不能依賴 Go 輸入邏輯（core/personal），
// 所以另寫一份；store_format_test.go 保證與 personal.StoreFormat 相同。
const UserStoreFormat = 8
