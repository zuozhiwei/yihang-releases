export const reportKinds: Record<string,string> = {crash:'客户端异常',ui:'界面异常',manual:'手动反馈'}
export const reportAreas: Record<string,string> = {
  startup:'程序运行',signin:'登录注册',map:'学习地图',lesson:'课程',practice:'练习',typing:'打字追捕',
  projects:'项目挑战',jobs:'小组任务',growth:'我的成长',people:'师父与同学',questions:'学习问答',settings:'账号与设置',
  messages:'消息',review:'评审',other:'其他页面',
}
export const reportPlatforms:Record<string,string> = {
  'windows-x64':'Windows 安装版','windows-x64-portable':'Windows 便携版','macos-arm64':'Mac · Apple 芯片','macos-x64':'Mac · Intel 芯片',
  desktop:'桌面版',web:'网页版',
}
export const reportLabels:Record<string,string> = {
  startup:'启动失败',exit:'异常退出，原因未确认',panic:'程序崩溃',fatal:'运行时错误',feedback:'手动反馈',
}
export type Issue = {
  id:string;kind:'manual'|'crash'|'ui';category:string;version:string;platform:string;area:string
  frames:string[];occurredAt:string;description:string
}
