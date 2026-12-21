const path = require('path')
const { ConsoleRemotePlugin } = require('@openshift-console/dynamic-plugin-sdk-webpack')

const isProd = process.env.NODE_ENV === 'production'

module.exports = {
  mode: isProd ? 'production' : 'development',
  // No traditional entry — ConsoleRemotePlugin generates the federated remote entry.
  entry: {},
  output: {
    path: path.resolve(__dirname, 'dist'),
    filename: '[name]-bundle.js',
    chunkFilename: '[name]-chunk.js',
    publicPath: 'auto',
  },
  resolve: {
    extensions: ['.ts', '.tsx', '.js', '.jsx'],
  },
  module: {
    rules: [
      {
        test: /\.tsx?$/,
        exclude: /node_modules/,
        use: [
          {
            loader: 'ts-loader',
            options: { transpileOnly: true },
          },
        ],
      },
      {
        test: /\.css$/,
        use: ['style-loader', 'css-loader'],
      },
    ],
  },
  plugins: [
    new ConsoleRemotePlugin({
      pluginMetadata: {
        name: 'pcap-console-plugin',
        version: '0.1.0',
        displayName: 'Packet Capture',
        description: 'Node and pod packet capture for OpenShift',
        exposedModules: {
          PcapPage: './src/components/PcapPage.tsx',
        },
        dependencies: {
          '@console/pluginAPI': '*',
        },
      },
      extensions: [
        {
          type: 'console.navigation/href',
          properties: {
            id: 'pcap-dashboard-nav',
            name: 'Packet Capture',
            href: '/pcap',
            perspective: 'admin',
            section: 'networking',
          },
        },
        {
          type: 'console.page/route',
          properties: {
            exact: false,
            path: '/pcap',
            component: { $codeRef: 'PcapPage' },
          },
        },
      ],
    }),
  ],
  devServer: {
    port: 9001,
    historyApiFallback: true,
  },
  optimization: {
    chunkIds: isProd ? 'deterministic' : 'named',
  },
}
